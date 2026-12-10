package voice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// ===== 随机播放 =====
//
// ⭐ 随机的单位是「作品」: 成系列的一整部 (groupBySeries + isSeries, 与系列清单同一份归组, 类型看第一集),
// 或一篇单篇 (没有系列名, 或系列不到两集 —— 与 singlesOnlyWhere 同一门槛)。系列内的先后是输入顺序,
// 也就是仓储按 episodeOrder 排好的顺序 (与详情的「同一系列」同一份)。
//
// ⭐ 顺序 = 各作品按 shuffleKey(seed, 锚) 排: 每个作品的位置只取决于 seed 与它自己, 与库里还有哪些作品无关 ——
// 删掉一部不会让其余作品换位置, 游标因此可以记「下一个作品是谁」而不是第几个。
//
// ⭐ 作品集合固定在第一页那一刻 (快照记在游标里)。快照同时卡 id 与入库时刻:
// TiDB 的自增 id 只保证唯一、不保证跨实例单调 (各实例按段缓存, devdb 的 id 就从几十跳到了三万),
// 只卡 id 上限挡不住「id 更小但更晚入库」的新行; 入库时刻由库的 CURRENT_TIMESTAMP 写入, 新行不会早于快照。
// 两者都卡, 只有「与快照最后一行同一秒入库、且 id 又不大于上限」的新行才挡不住。

// ErrInvalidShuffle 随机播放的参数不合法 (api 层映射成 InvalidArgument)。
var ErrInvalidShuffle = errors.New("随机播放参数不合法")

const (
	shuffleDefaultLimit = 20
	// shuffleMaxLimit 执行方自己的上限 (网关按契约另有更小的上限)。
	shuffleMaxLimit = 100
	shuffleSeedMax  = 64
	// shuffleCursorMax 游标长度上限: 正常的游标一百多字节, 超出的按坏游标处理。
	shuffleCursorMax = 1024
	// shuffleCursorVersion 游标格式的版本; 改格式时加一, 旧游标按坏游标处理 (从头开始)。
	shuffleCursorVersion = 1
)

// ShuffleQuery 随机播放一页的请求。
type ShuffleQuery struct {
	VoiceType string  // 必填: audio_drama / hanmai
	Seed      *string // nil = 不给
	Cursor    string  // 上一页的 NextCursor; 第一页为空
	Limit     int
}

// ShufflePage 随机播放的一页: 按播放顺序的各集、下一页游标 (这一轮放完为空) 与这一轮的 seed。
type ShufflePage struct {
	Items      []*Voice
	NextCursor string
	Seed       string
}

// shuffleSnapshot 作品集合的快照: 第一页那一刻全库最大的 id 与最晚的入库时刻 (Unix 秒)。
type shuffleSnapshot struct {
	MaxID      int64 `json:"i"`
	MaxCreated int64 `json:"c"`
}

func snapshotOf(eps []SeriesEpisode) shuffleSnapshot {
	var s shuffleSnapshot
	for _, e := range eps {
		s.MaxID = max(s.MaxID, e.ID)
		s.MaxCreated = max(s.MaxCreated, e.CreatedUnix)
	}
	return s
}

func (s shuffleSnapshot) contains(e SeriesEpisode) bool {
	return e.ID <= s.MaxID && e.CreatedUnix <= s.MaxCreated
}

// shuffleCursor 游标内容 (base64url 编码的 JSON, 对客户端不透明)。
// Anchor / Played: 下一集所在作品的锚, 与这个作品已经放了几集。
type shuffleCursor struct {
	Version   int    `json:"v"`
	VoiceType string `json:"t"`
	Seed      string `json:"s"`
	shuffleSnapshot
	Anchor int64 `json:"a"`
	Played int   `json:"p"`
}

func encodeShuffleCursor(c shuffleCursor) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("编码随机播放游标失败: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// decodeShuffleCursor 解不开、版本不对、内容不合法时 ok=false (调用方按没带处理)。
func decodeShuffleCursor(s string) (shuffleCursor, bool) {
	if s == "" || len(s) > shuffleCursorMax {
		return shuffleCursor{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return shuffleCursor{}, false
	}
	var c shuffleCursor
	if json.Unmarshal(b, &c) != nil || c.Version != shuffleCursorVersion || c.VoiceType == "" ||
		c.Seed == "" || len(c.Seed) > shuffleSeedMax || c.Played < 0 {
		return shuffleCursor{}, false
	}
	return c, true
}

// shuffleUnit 一个作品: 锚 (系列 = 第一集的 id, 单篇 = 自己的 id)、按播放顺序的各集、排序键。
type shuffleUnit struct {
	anchor int64
	ids    []int64
	key    uint64
}

// shuffleUnits 把全部各集 (已按 出品方, 系列名, episodeOrder 排好) 分成作品, 只留 voiceType 这一类 (纯函数)。
// 系列的类型看第一集 (整部跟着第一集走), 单篇看自己。
func shuffleUnits(eps []SeriesEpisode, voiceType string) []shuffleUnit {
	var units []shuffleUnit
	inSeries := map[int64]bool{}
	for _, g := range groupBySeries(eps) {
		if !g.isSeries() {
			continue
		}
		u := shuffleUnit{anchor: g.first().ID}
		for _, e := range g.eps {
			inSeries[e.ID] = true
			u.ids = append(u.ids, e.ID)
		}
		if g.first().VoiceType == voiceType {
			units = append(units, u)
		}
	}
	for _, e := range eps {
		if !inSeries[e.ID] && e.VoiceType == voiceType {
			units = append(units, shuffleUnit{anchor: e.ID, ids: []int64{e.ID}})
		}
	}
	return units
}

// shuffleKey 作品在这个 seed 下的排序键: sha256(seed, 0, 锚的 8 字节大端) 的前 8 字节。
func shuffleKey(seed string, anchor int64) uint64 {
	h := sha256.New()
	h.Write([]byte(seed))
	h.Write([]byte{0})
	var a [8]byte
	binary.BigEndian.PutUint64(a[:], uint64(anchor))
	h.Write(a[:])
	return binary.BigEndian.Uint64(h.Sum(nil)[:8])
}

// unitBefore (key, 锚) 的全序 —— 锚兜住排序键相同的极小概率。
func unitBefore(ka uint64, aa int64, kb uint64, ab int64) bool {
	if ka != kb {
		return ka < kb
	}
	return aa < ab
}

// orderUnits 按 seed 排作品 (原地)。
func orderUnits(units []shuffleUnit, seed string) {
	for i := range units {
		units[i].key = shuffleKey(seed, units[i].anchor)
	}
	sort.Slice(units, func(i, j int) bool {
		return unitBefore(units[i].key, units[i].anchor, units[j].key, units[j].anchor)
	})
}

// shufflePos 下一集的位置: 哪个作品 (锚)、这个作品已经放了几集。
type shufflePos struct {
	anchor int64
	played int
}

// pageFrom 从 pos 开始 (nil = 这一轮的开头) 取 limit 集, 返回这些 id 与下一页的位置 (放完为 nil)。
//
// 锚还在: 从它的第 played 集接着放 (那一部放完就接下一个作品)。
// 锚不在了 (那一部被删 / 改了系列): 从排在它后面的第一个作品开始 —— 其余作品的位置不受影响。
func pageFrom(units []shuffleUnit, pos *shufflePos, seed string, limit int) ([]int64, *shufflePos) {
	i, idx := 0, 0
	if pos != nil {
		key := shuffleKey(seed, pos.anchor)
		i = sort.Search(len(units), func(k int) bool {
			return !unitBefore(units[k].key, units[k].anchor, key, pos.anchor)
		})
		if i < len(units) && units[i].anchor == pos.anchor {
			idx = pos.played
		}
	}
	var ids []int64
	for i < len(units) && len(ids) < limit {
		if idx >= len(units[i].ids) {
			i, idx = i+1, 0
			continue
		}
		take := min(limit-len(ids), len(units[i].ids)-idx)
		ids = append(ids, units[i].ids[idx:idx+take]...)
		idx += take
	}
	for i < len(units) && idx >= len(units[i].ids) {
		i, idx = i+1, 0
	}
	if i >= len(units) {
		return ids, nil
	}
	return ids, &shufflePos{anchor: units[i].anchor, played: idx}
}

// newShuffleSeed 服务端生成的种子 (26 个 base32 字符, 密码学随机)。
func newShuffleSeed() string { return rand.Text() }

func (s *service) Shuffle(ctx context.Context, q ShuffleQuery) (*ShufflePage, error) {
	if q.VoiceType == "" {
		return nil, fmt.Errorf("%w: voice_type 必填 (音声与喊麦不混放)", ErrInvalidShuffle)
	}
	if q.Seed != nil && (*q.Seed == "" || len(*q.Seed) > shuffleSeedMax) {
		return nil, fmt.Errorf("%w: seed 长度应为 1–%d 字节", ErrInvalidShuffle, shuffleSeedMax)
	}
	cur, resume := decodeShuffleCursor(q.Cursor)
	if resume {
		if cur.VoiceType != q.VoiceType {
			return nil, fmt.Errorf("%w: cursor 是另一类 (%s) 的", ErrInvalidShuffle, cur.VoiceType)
		}
		if q.Seed != nil && *q.Seed != cur.Seed {
			return nil, fmt.Errorf("%w: seed 与 cursor 里的不一致", ErrInvalidShuffle)
		}
	}
	var seed string
	switch {
	case resume:
		seed = cur.Seed
	case q.Seed != nil:
		seed = *q.Seed
	default:
		seed = newShuffleSeed()
	}

	eps, err := s.repo.ListEpisodes(ctx)
	if err != nil {
		return nil, err
	}
	snap := cur.shuffleSnapshot
	if !resume {
		snap = snapshotOf(eps)
	}
	kept := make([]SeriesEpisode, 0, len(eps))
	for _, e := range eps {
		if snap.contains(e) {
			kept = append(kept, e)
		}
	}
	units := shuffleUnits(kept, q.VoiceType)
	orderUnits(units, seed)

	var pos *shufflePos
	if resume {
		pos = &shufflePos{anchor: cur.Anchor, played: cur.Played}
	}
	limit := q.Limit
	if limit < 1 {
		limit = shuffleDefaultLimit
	}
	ids, next := pageFrom(units, pos, seed, min(limit, shuffleMaxLimit))

	items, err := s.voicesInOrder(ctx, ids)
	if err != nil {
		return nil, err
	}
	page := &ShufflePage{Items: items, Seed: seed}
	if next != nil {
		page.NextCursor, err = encodeShuffleCursor(shuffleCursor{Version: shuffleCursorVersion, VoiceType: q.VoiceType, Seed: seed,
			shuffleSnapshot: snap, Anchor: next.anchor, Played: next.played})
		if err != nil {
			return nil, err
		}
	}
	return page, nil
}

// voicesInOrder 按 ids 的顺序取卡片。两次读库之间被删掉的那集不在结果里 (跳过, 不当错误)。
func (s *service) voicesInOrder(ctx context.Context, ids []int64) ([]*Voice, error) {
	rows, err := s.repo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*Voice, len(rows))
	for _, v := range rows {
		byID[v.ID] = v
	}
	out := make([]*Voice, 0, len(ids))
	for _, id := range ids {
		if v, ok := byID[id]; ok {
			out = append(out, v)
		}
	}
	return out, nil
}
