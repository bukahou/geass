package library

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// 组合筛选的数量上限 (与网关契约的 maxItems / maxLength 相同)。
const (
	voiceMaxTags       = 20
	voiceMaxAuthorLen  = 255
	voiceDefaultLimit  = 20
	voiceMaxLimit      = 50
	voiceSeedMax       = 64
	voiceCursorMax     = 512
	voiceCursorVersion = 1
)

// VoiceQueryService 音声组合筛选与音声页: 取三路素材 → 合并 → 筛 → 排 → 键集分页 / 挑选。
type VoiceQueryService struct {
	src     VoiceSources
	newSeed func() string
	now     func() time.Time
}

// NewVoiceQueryService 构造组合筛选与音声页。
func NewVoiceQueryService(src VoiceSources) *VoiceQueryService {
	return &VoiceQueryService{src: src, newSeed: rand.Text, now: time.Now}
}

func badVoiceQuery(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBadVoiceQuery, fmt.Sprintf(format, args...))
}

// criteriaOf 校验条件 (不合法 → ErrBadVoiceQuery, ⛔ 不静默取一边或回落默认值)。
// 库的取值由网关按契约的枚举校验; 这里只要求给了 (不存在的库得到空列表)。
func criteriaOf(f *libraryv1.VoiceFilter) (VoiceCriteria, error) {
	if f.GetVoiceType() == "" {
		return VoiceCriteria{}, badVoiceQuery("voice_type 必填 (audio_drama / hanmai)")
	}
	c := VoiceCriteria{
		VoiceType: f.GetVoiceType(), NoTags: f.GetNoTags(), Author: f.GetAuthor(),
		SeriesKind: f.GetSeriesKind(), ListenStatus: f.GetListenStatus(), Rating: f.GetRating(),
		Duration: f.GetDuration(), FavoritesOnly: f.GetFavoritesOnly(),
	}
	if len(f.GetTagIds()) > voiceMaxTags {
		return VoiceCriteria{}, badVoiceQuery("标签最多 %d 个, 收到 %d 个", voiceMaxTags, len(f.GetTagIds()))
	}
	for _, t := range f.GetTagIds() {
		if t <= 0 {
			return VoiceCriteria{}, badVoiceQuery("标签 id 必须为正整数, 收到 %d", t)
		}
		if !slices.Contains(c.TagIDs, t) {
			c.TagIDs = append(c.TagIDs, t)
		}
	}
	slices.Sort(c.TagIDs)
	if c.NoTags && len(c.TagIDs) > 0 {
		return VoiceCriteria{}, badVoiceQuery("标签与「没有标签」不能同时给")
	}
	if len(c.Author) > voiceMaxAuthorLen {
		return VoiceCriteria{}, badVoiceQuery("作者最长 %d 字节", voiceMaxAuthorLen)
	}
	if _, ok := libraryv1.VoiceSeriesKind_name[int32(c.SeriesKind)]; !ok {
		return VoiceCriteria{}, badVoiceQuery("series_kind 不认识: %d", c.SeriesKind)
	}
	if _, ok := libraryv1.VoiceListenStatus_name[int32(c.ListenStatus)]; !ok {
		return VoiceCriteria{}, badVoiceQuery("listen_status 不认识: %d", c.ListenStatus)
	}
	if _, ok := libraryv1.VoiceRatingRange_name[int32(c.Rating)]; !ok {
		return VoiceCriteria{}, badVoiceQuery("rating 不认识: %d", c.Rating)
	}
	if c.Duration != libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_UNSPECIFIED {
		if _, ok := durationRangeOf(c.Duration); !ok {
			return VoiceCriteria{}, badVoiceQuery("duration 不认识: %d", c.Duration)
		}
	}
	if len(f.GetDurations()) > len(voiceDurationRanges) {
		return VoiceCriteria{}, badVoiceQuery("durations 最多 %d 个, 收到 %d 个", len(voiceDurationRanges), len(f.GetDurations()))
	}
	for _, d := range f.GetDurations() {
		if _, ok := durationRangeOf(d); !ok {
			return VoiceCriteria{}, badVoiceQuery("durations 里有不认识的档: %d", d)
		}
		if !slices.Contains(c.Durations, d) {
			c.Durations = append(c.Durations, d)
		}
	}
	slices.Sort(c.Durations)
	if len(c.Durations) > 0 && c.Duration != libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_UNSPECIFIED {
		return VoiceCriteria{}, badVoiceQuery("duration 与 durations 不能同时给")
	}
	return c, nil
}

// digest 查询摘要 (库 + 归一化后的条件 + 顺序): 游标只能接着同一查询用。不含页大小 —— 键集翻页换页大小不会错开。
func (c VoiceCriteria) digest(order libraryv1.VoiceOrder) string {
	tags := make([]string, len(c.TagIDs))
	for i, t := range c.TagIDs {
		tags[i] = strconv.FormatInt(t, 10)
	}
	canon := strings.Join([]string{
		"v1", c.VoiceType, strings.Join(tags, ","), strconv.FormatBool(c.NoTags), strconv.Quote(c.Author),
		c.SeriesKind.String(), c.ListenStatus.String(), c.Rating.String(), c.Duration.String(),
		strconv.FormatBool(c.FavoritesOnly), order.String(),
	}, "|")
	// 多选时长档追加在末尾, 只在给了时出现: 不带它的查询摘要与加这个条件之前相同 (翻页途中的游标不失效)。
	if len(c.Durations) > 0 {
		ds := make([]string, len(c.Durations))
		for i, d := range c.Durations {
			ds[i] = d.String()
		}
		canon += "|durations=" + strings.Join(ds, ",")
	}
	sum := sha256.Sum256([]byte(canon))
	return hex.EncodeToString(sum[:8])
}

// orderOf 不给 = 默认 (voiceOrders[0]); 不认识的 → ErrBadVoiceQuery。
func orderOf(o libraryv1.VoiceOrder) (libraryv1.VoiceOrder, error) {
	if o == libraryv1.VoiceOrder_VOICE_ORDER_UNSPECIFIED {
		return voiceOrders[0], nil
	}
	if !slices.Contains(voiceOrders, o) {
		return 0, badVoiceQuery("order 不认识: %d", o)
	}
	return o, nil
}

// voiceCursor 游标内容 (base64url 编码的 JSON, 对客户端不透明): 查询摘要、随机种子、本页最后一集的排序键。
type voiceCursor struct {
	V int          `json:"v"`
	Q string       `json:"q"`
	S string       `json:"s,omitempty"`
	K voiceSortKey `json:"k"`
}

func encodeVoiceCursor(c voiceCursor) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("编码音声筛选游标失败: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func decodeVoiceCursor(s string) (voiceCursor, bool) {
	if len(s) > voiceCursorMax {
		return voiceCursor{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return voiceCursor{}, false
	}
	var c voiceCursor
	if json.Unmarshal(b, &c) != nil || c.V != voiceCursorVersion || c.Q == "" || len(c.S) > voiceSeedMax {
		return voiceCursor{}, false
	}
	return c, true
}

// QueryVoices 列表的一页。参数不合法 → ErrBadVoiceQuery; 任一路素材取不到 → 原样返回错误 (⛔ 不拿缺了个人记录的结果冒充)。
func (s *VoiceQueryService) QueryVoices(ctx context.Context, req *libraryv1.QueryVoicesRequest) (*libraryv1.QueryVoicesResponse, error) {
	c, err := criteriaOf(req.GetFilter())
	if err != nil {
		return nil, err
	}
	order, err := orderOf(req.GetOrder())
	if err != nil {
		return nil, err
	}
	size := int(req.GetLimit())
	switch {
	case size == 0:
		size = voiceDefaultLimit
	case size < 1 || size > voiceMaxLimit:
		return nil, badVoiceQuery("limit 应在 1–%d 之间, 收到 %d", voiceMaxLimit, size)
	}
	digest := c.digest(order)
	var cur *voiceCursor
	if req.GetCursor() != "" {
		dc, ok := decodeVoiceCursor(req.GetCursor())
		if !ok {
			return nil, badVoiceQuery("cursor 无效: 只能用上一页响应里的 next_cursor")
		}
		if dc.Q != digest {
			return nil, badVoiceQuery("cursor 与这一次的查询不符: 翻页时库、条件、顺序都要与取上一页时相同")
		}
		cur = &dc
	}
	seed, err := s.seedOf(order, req.Seed, cur)
	if err != nil {
		return nil, err
	}

	rows, err := s.load(ctx, c.VoiceType)
	if err != nil {
		return nil, err
	}
	list := admittedSorted(rows, c, order, seed)

	start := 0
	if cur != nil {
		start = sort.Search(len(list), func(i int) bool { return cur.K.less(list[i].key) })
	}
	end := min(start+size, len(list))
	resp := &libraryv1.QueryVoicesResponse{Items: make([]*libraryv1.VoiceItem, 0, end-start), Total: int64(len(list)), Seed: seed, Order: order}
	for _, k := range list[start:end] {
		resp.Items = append(resp.Items, voiceItemOf(k.row))
	}
	if end < len(list) {
		resp.NextCursor, err = encodeVoiceCursor(voiceCursor{V: voiceCursorVersion, Q: digest, S: seed, K: list[end-1].key})
		if err != nil {
			return nil, err
		}
	}
	return resp, nil
}

// keyedRow 列表里的一行与它的排序键。
type keyedRow struct {
	row voiceRow
	key voiceSortKey
}

// admittedSorted 符合条件、不被这个顺序排除的各行, 按顺序排好 —— 列表与音声页的「前几集」都走它。
func admittedSorted(rows []voiceRow, c VoiceCriteria, order libraryv1.VoiceOrder, seed string) []keyedRow {
	var list []keyedRow
	for _, r := range rows {
		if c.admits(r, order) {
			list = append(list, keyedRow{r, sortKeyOf(order, seed, r)})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].key.less(list[j].key) })
	return list
}

// seedOf 随机顺序的种子: cursor 里的 > 请求给的 > 新生成; 两者都有且不同 → 不合法。别的顺序不收种子。
func (s *VoiceQueryService) seedOf(order libraryv1.VoiceOrder, given *string, cur *voiceCursor) (string, error) {
	if order != libraryv1.VoiceOrder_VOICE_ORDER_RANDOM {
		if given != nil {
			return "", badVoiceQuery("seed 只有随机顺序收")
		}
		return "", nil
	}
	if given != nil && (*given == "" || len(*given) > voiceSeedMax) {
		return "", badVoiceQuery("seed 长度应为 1–%d 字节", voiceSeedMax)
	}
	switch {
	case cur != nil:
		if cur.S == "" {
			return "", badVoiceQuery("cursor 无效: 随机顺序的 cursor 缺种子")
		}
		if given != nil && *given != cur.S {
			return "", badVoiceQuery("seed 与 cursor 里的不一致")
		}
		return cur.S, nil
	case given != nil:
		return *given, nil
	}
	return s.newSeed(), nil
}

func voiceItemOf(r voiceRow) *libraryv1.VoiceItem {
	it := &libraryv1.VoiceItem{MediaId: r.ID, MyRating: r.stars, Favorited: r.favorited}
	if r.progress != nil {
		it.Progress = r.progress.Progress
	}
	return it
}

// GetVoiceFilterOptions 筛选项。库没给 → ErrBadVoiceQuery。
func (s *VoiceQueryService) GetVoiceFilterOptions(ctx context.Context, voiceType string) (*libraryv1.GetVoiceFilterOptionsResponse, error) {
	if voiceType == "" {
		return nil, badVoiceQuery("voice_type 必填 (audio_drama / hanmai)")
	}
	rows, err := s.load(ctx, voiceType)
	if err != nil {
		return nil, err
	}
	return voiceFilterOptions(voiceType, rows), nil
}

// voiceData 一次请求取到的全部素材: 这一库的各行 (目录 × 我的记录) + 系列清单 + 我的全部音声记录 (系列里别的库的集要用)。
type voiceData struct {
	rows     []voiceRow
	series   []VoiceSeries
	progress map[int64]*VoiceProgress
	marks    VoiceMarks
}

// load 三路素材并发取, 一路失败整个失败。
func (s *VoiceQueryService) load(ctx context.Context, voiceType string) ([]voiceRow, error) {
	d, err := s.loadData(ctx, voiceType)
	if err != nil {
		return nil, err
	}
	return d.rows, nil
}

func (s *VoiceQueryService) loadData(ctx context.Context, voiceType string) (voiceData, error) {
	var (
		catalog  VoiceCatalog
		progress []VoiceProgress
		marks    VoiceMarks
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		catalog, err = s.src.Catalog.ListVoiceCatalog(gctx, voiceType)
		return err
	})
	g.Go(func() (err error) {
		progress, err = s.src.Progress.ListVoiceProgress(gctx)
		return err
	})
	g.Go(func() (err error) {
		marks, err = s.src.Marks.ListVoiceMarks(gctx)
		return err
	})
	if err := g.Wait(); err != nil {
		return voiceData{}, err
	}
	return voiceData{
		rows: joinVoiceRows(catalog.Entries, progress, marks), series: catalog.Series,
		progress: progressByID(progress), marks: marks,
	}, nil
}
