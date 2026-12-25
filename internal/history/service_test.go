package history

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"testing"
	"time"

	"connectrpc.com/connect"
	"gorm.io/gorm"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

// memRepo 是 Repository 契约的内存实现, 给不连库的 CI 验 service 的分支。
// ⚠️ 它必须和 SQL 实现同一套语义 (一集一行、按集精确匹配、没命中返回 gorm.ErrRecordNotFound) ——
// 语义由 history_integration_test.go 在真库上验。
type memRepo struct {
	rows   []*History
	nextID int64
	clock  time.Time
	// dropOnUpdate 模拟「读到之后行被删掉」: 下一次按主键更新时先删掉这一行。
	dropOnUpdate bool
}

func newMemRepo() *memRepo { return &memRepo{clock: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)} }

// tick 让每次写入的 played_at 严格递增, 排序结果不依赖同一秒内的写入顺序。
func (m *memRepo) tick() time.Time {
	m.clock = m.clock.Add(time.Second)
	return m.clock
}

func (m *memRepo) latestFirst(rows []*History) {
	sort.SliceStable(rows, func(i, j int) bool {
		if !rows[i].PlayedAt.Equal(rows[j].PlayedAt) {
			return rows[i].PlayedAt.After(rows[j].PlayedAt)
		}
		return rows[i].ID > rows[j].ID
	})
}

func (m *memRepo) ListLatestPerMedia(_ context.Context, userID binuuid.ID, filter ListFilter, _ *listposition.Row, offset, limit int) ([]*History, int64, error) {
	allowed := map[string]bool{}
	for _, t := range filter.MediaTypes {
		allowed[t] = true
	}
	var mine []*History
	for _, r := range m.rows {
		if r.UserID == userID && (len(filter.MediaTypes) == 0 || allowed[r.MediaType]) {
			mine = append(mine, r)
		}
	}
	m.latestFirst(mine)
	type work struct {
		mt string
		id int64
	}
	seen := map[work]bool{}
	var latest []*History
	for _, r := range mine {
		w := work{r.MediaType, r.MediaID}
		if !seen[w] {
			seen[w] = true
			if !filter.UnfinishedOnly || !r.IsCompleted {
				latest = append(latest, r)
			}
		}
	}
	total := int64(len(latest))
	if offset >= len(latest) {
		return []*History{}, total, nil
	}
	end := min(offset+limit, len(latest))
	return latest[offset:end], total, nil
}

func (m *memRepo) GetLatestByUserAndMedia(_ context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*History, error) {
	var hits []*History
	for _, r := range m.rows {
		if r.UserID == userID && r.MediaType == mediaType && r.MediaID == mediaID {
			hits = append(hits, r)
		}
	}
	if len(hits) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	m.latestFirst(hits)
	c := *hits[0]
	return &c, nil
}

func (m *memRepo) ListByUserAndMedia(_ context.Context, userID binuuid.ID, mediaType string, mediaID int64) ([]*History, error) {
	hits := []*History{}
	for _, r := range m.rows {
		if r.UserID == userID && r.MediaType == mediaType && r.MediaID == mediaID {
			c := *r
			hits = append(hits, &c)
		}
	}
	m.latestFirst(hits)
	return hits, nil
}

func (m *memRepo) ListByUserAndMedias(_ context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*History, error) {
	hits := []*History{}
	for _, r := range m.rows {
		if r.UserID == userID && r.MediaType == mediaType && slices.Contains(mediaIDs, r.MediaID) {
			c := *r
			hits = append(hits, &c)
		}
	}
	m.latestFirst(hits)
	return hits, nil
}

func (m *memRepo) GetByUserMediaEpisode(_ context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32) (*History, error) {
	for _, r := range m.rows {
		if r.UserID == userID && r.MediaType == mediaType && r.MediaID == mediaID && r.Episode == episode {
			c := *r
			return &c, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

// find 按唯一键找行 (假实现等同「有唯一键」的库)。
func (m *memRepo) find(h *History) *History {
	for _, r := range m.rows {
		if r.UserID == h.UserID && r.MediaType == h.MediaType && r.MediaID == h.MediaID && r.Episode == h.Episode {
			return r
		}
	}
	return nil
}

func (m *memRepo) InsertPlay(ctx context.Context, h *History) error {
	if r := m.find(h); r != nil {
		return m.TouchPlayedAtByID(ctx, r.ID)
	}
	return m.insert(h)
}

func (m *memRepo) InsertProgress(ctx context.Context, h *History) error {
	if r := m.find(h); r != nil {
		return m.UpdateProgressByID(ctx, r.ID, h.WatchDuration, h.TotalDuration, h.ProgressPercent, h.IsCompleted)
	}
	return m.insert(h)
}

func (m *memRepo) insert(h *History) error {
	m.nextID++
	c := *h
	c.ID = m.nextID
	if c.PlayedAt.IsZero() {
		c.PlayedAt = m.tick()
	}
	m.rows = append(m.rows, &c)
	return nil
}

func (m *memRepo) byID(id int64) *History {
	if m.dropOnUpdate {
		m.dropOnUpdate = false
		for i, r := range m.rows {
			if r.ID == id {
				m.rows = append(m.rows[:i], m.rows[i+1:]...)
				break
			}
		}
	}
	for _, r := range m.rows {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (m *memRepo) UpdateProgressByID(_ context.Context, id int64, watchDuration, totalDuration int32, progressPercent float64, isCompleted bool) error {
	r := m.byID(id)
	if r == nil {
		return gorm.ErrRecordNotFound
	}
	r.WatchDuration, r.TotalDuration = watchDuration, totalDuration
	r.ProgressPercent, r.IsCompleted = progressPercent, isCompleted
	r.PlayedAt = m.tick()
	return nil
}

func (m *memRepo) TouchPlayedAtByID(_ context.Context, id int64) error {
	r := m.byID(id)
	if r == nil {
		return gorm.ErrRecordNotFound
	}
	r.PlayedAt = m.tick()
	return nil
}

func (m *memRepo) episodes(userID binuuid.ID, mediaType string, mediaID int64) map[int32]*History {
	out := map[int32]*History{}
	for _, r := range m.rows {
		if r.UserID == userID && r.MediaType == mediaType && r.MediaID == mediaID {
			out[r.Episode] = r
		}
	}
	return out
}

func Test进度_换集不覆盖也不丢上一集(t *testing.T) {
	repo := newMemRepo()
	svc := NewService(repo, emptyMediaClient{}, nil)
	ctx, user := context.Background(), uid(t)

	if _, err := svc.UpdateProgress(ctx, user, mediatype.Drama, 7, 1, 600, 2400); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, user, mediatype.Drama, 7, 2, 30, 2400); err != nil {
		t.Fatal(err)
	}

	eps := repo.episodes(user, mediatype.Drama, 7)
	if len(eps) != 2 || eps[1].WatchDuration != 600 || eps[2].WatchDuration != 30 {
		t.Fatalf("应有第 1 集 600 秒、第 2 集 30 秒两行, 实际 %+v", eps)
	}
	latest, err := svc.GetProgress(ctx, user, mediatype.Drama, 7)
	if err != nil || latest == nil || latest.Episode != 2 {
		t.Fatalf("作品级进度应是第 2 集, 实际 %+v err=%v", latest, err)
	}
}

func Test进度_未带集号记在第1集(t *testing.T) {
	repo := newMemRepo()
	svc := NewService(repo, emptyMediaClient{}, nil)
	ctx, user := context.Background(), uid(t)

	if err := svc.RecordPlay(ctx, user, mediatype.Movie, 3, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, user, mediatype.Movie, 3, 0, 100, 6000); err != nil {
		t.Fatal(err)
	}
	eps := repo.episodes(user, mediatype.Movie, 3)
	if len(eps) != 1 || eps[1] == nil || eps[1].WatchDuration != 100 {
		t.Fatalf("单集资源应只有第 1 集一行且进度 100 秒, 实际 %+v", eps)
	}
}

func Test进度_读到之后行被删就插入新行(t *testing.T) {
	repo := newMemRepo()
	svc := NewService(repo, emptyMediaClient{}, nil)
	ctx, user := context.Background(), uid(t)

	if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, 5, 1, 10, 1440); err != nil {
		t.Fatal(err)
	}
	repo.dropOnUpdate = true
	if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, 5, 1, 20, 1440); err != nil {
		t.Fatal(err)
	}
	eps := repo.episodes(user, mediatype.Anime, 5)
	if eps[1] == nil || eps[1].WatchDuration != 20 {
		t.Fatalf("行被删后这次进度应作为新行写入, 实际 %+v", eps)
	}
}

func Test观看日志_换集后按这一集的上次位置算(t *testing.T) {
	repo := newMemRepo()
	log := &fakeLog{}
	svc := NewService(repo, emptyMediaClient{}, log)
	ctx, user := context.Background(), uid(t)

	if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, 9, 1, 1200, 1440); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordPlay(ctx, user, mediatype.Anime, 9, 2); err != nil {
		t.Fatal(err)
	}
	// 第 2 集是 20 秒前开始播放的 (内存时钟比真实时间早, 这里按真实时间回拨)
	repo.episodes(user, mediatype.Anime, 9)[2].PlayedAt = time.Now().Add(-20 * time.Second)
	log.rows = nil
	if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, 9, 2, 15, 1440); err != nil {
		t.Fatal(err)
	}
	if len(log.rows) != 1 || log.rows[0].Episode != 2 || log.rows[0].Seconds != 15 {
		t.Fatalf("第 2 集看了 15 秒应记一段 15 秒, 实际 %+v", log.rows)
	}
}

func Test列表_每部作品一条且按作品分页(t *testing.T) {
	repo := newMemRepo()
	svc := NewService(repo, emptyMediaClient{}, nil)
	ctx, user := context.Background(), uid(t)

	for _, ep := range []int32{1, 2, 3} {
		if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, 1, ep, 100, 1440); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.UpdateProgress(ctx, user, mediatype.Drama, 2, 1, 100, 2400); err != nil {
		t.Fatal(err)
	}

	page, err := svc.List(ctx, user, ListFilter{}, PageRequest{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("两部作品应 2 条, 实际 total=%d items=%d", page.Total, len(page.Items))
	}
	if page.Items[0].MediaType != mediatype.Drama || page.Items[1].Episode != 3 {
		t.Errorf("应 drama 在前 (最近), anime 显示最近的第 3 集; 实际 %s / 第 %d 集",
			page.Items[0].MediaType, page.Items[1].Episode)
	}
}

// 「没看过」与「此类型没有进度」都是正常结果: 成功返回、item 缺失 —— ⛔ 不报 NotFound / InvalidArgument。
// (报错会让网关的调用 span 标成错误、作品页误报「进度不可用」; 对外的 404 / 400 由网关按这两个结果自己给。)
// 阳性对照: 有记录时同一请求带上这一集, trackable=true。
func Test接口_没有记录回空而不是报错(t *testing.T) {
	repo := newMemRepo()
	api := NewAPI(NewService(repo, emptyMediaClient{}, nil))
	ctx, user := context.Background(), uid(t)

	progressReq := connect.NewRequest(&historyv1.GetProgressRequest{MediaType: mediatype.Anime, MediaId: 11})
	progressReq.Header().Set(MetadataKeyUserID, user.String())
	episodeReq := connect.NewRequest(&historyv1.GetAnimeEpisodeProgressRequest{AnimeId: 11, Episode: 2})
	episodeReq.Header().Set(MetadataKeyUserID, user.String())

	got, err := api.GetProgress(ctx, progressReq)
	if err != nil {
		t.Fatalf("没看过的作品不该报错, 实际 %v", err)
	}
	if got.Msg.GetItem() != nil || !got.Msg.GetTrackable() {
		t.Fatalf("没看过的作品应是 item 缺失 + trackable=true, 实际 %+v", got.Msg)
	}
	ep, err := api.GetAnimeEpisodeProgress(ctx, episodeReq)
	if err != nil || ep.Msg.GetItem() != nil {
		t.Fatalf("没看过的那一集应成功且 item 缺失, 实际 %+v err=%v", ep, err)
	}

	if _, err := NewService(repo, emptyMediaClient{}, nil).UpdateProgress(ctx, user, mediatype.Anime, 11, 2, 60, 1440); err != nil {
		t.Fatal(err)
	}
	got, err = api.GetProgress(ctx, progressReq)
	if err != nil || got.Msg.GetItem().GetEpisode() != 2 || !got.Msg.GetTrackable() {
		t.Fatalf("有记录后应返回第 2 集, 实际 %v err=%v", got, err)
	}
	if ep, err := api.GetAnimeEpisodeProgress(ctx, episodeReq); err != nil || ep.Msg.GetItem().GetEpisode() != 2 {
		t.Fatalf("有记录后按集查应带回第 2 集, 实际 %v err=%v", ep, err)
	}

	// 存储层的其它错误不能被当成「没看过」
	if errors.Is(asHistoryNotFound(errors.New("连接断开")), ErrHistoryNotFound) {
		t.Fatal("非「没查到」的错误不该映射成 ErrHistoryNotFound")
	}
}

// 没有进度的类型 (专辑 / 单曲) 照实回答 trackable=false, ⛔ 不报错、不查库 ——
// 与 favorite.Check 的 favoritable 同一个模式。
func Test接口_没有进度的类型回答不可记录(t *testing.T) {
	api := NewAPI(progressFailSvc{err: errors.New("不该查库")})
	for _, mt := range []string{"album", "song"} {
		req := connect.NewRequest(&historyv1.GetProgressRequest{MediaType: mt, MediaId: 1})
		req.Header().Set(MetadataKeyUserID, uid(t).String())
		got, err := api.GetProgress(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: 没有进度的类型不该报错, 实际 %v", mt, err)
		}
		if got.Msg.GetTrackable() || got.Msg.GetItem() != nil {
			t.Fatalf("%s: 应是 trackable=false 且 item 缺失, 实际 %+v", mt, got.Msg)
		}
	}
}

// 「查失败」仍然是错误 (Internal), ⛔ 不能落成「没看过」—— 三种结果 (有 / 没有 / 查失败) 要分得开。
func Test接口_查进度失败仍报错(t *testing.T) {
	api := NewAPI(progressFailSvc{err: errors.New("连接断开")})
	req := connect.NewRequest(&historyv1.GetProgressRequest{MediaType: mediatype.Anime, MediaId: 1})
	req.Header().Set(MetadataKeyUserID, uid(t).String())
	if _, err := api.GetProgress(context.Background(), req); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("查库失败应回 Internal, 实际 %v", err)
	}
	epReq := connect.NewRequest(&historyv1.GetAnimeEpisodeProgressRequest{AnimeId: 1, Episode: 1})
	epReq.Header().Set(MetadataKeyUserID, uid(t).String())
	if _, err := api.GetAnimeEpisodeProgress(context.Background(), epReq); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("按集查库失败应回 Internal, 实际 %v", err)
	}
}

// progressFailSvc 的两个进度查询固定返回给定错误。
type progressFailSvc struct {
	Service
	err error
}

func (s progressFailSvc) GetProgress(context.Context, binuuid.ID, string, int64) (*HistoryView, error) {
	return nil, s.err
}

func (s progressFailSvc) GetAnimeEpisodeProgress(context.Context, binuuid.ID, int64, int32) (*HistoryView, error) {
	return nil, s.err
}

// 写入口缺作品 id (落成 0) 或给负数时一律 400, ⛔ 不写进库 —— 写操作的参数缺了不能按零值执行。
// 阳性对照: 正常 id 照常写入。
func Test接口_写入缺作品id被拒(t *testing.T) {
	repo := newMemRepo()
	api := NewAPI(NewService(repo, emptyMediaClient{}, nil))
	ctx, user := context.Background(), uid(t)

	play := func(id int64) error {
		r := connect.NewRequest(&historyv1.RecordPlayRequest{MediaType: mediatype.Anime, MediaId: id, Episode: 1})
		r.Header().Set(MetadataKeyUserID, user.String())
		_, err := api.RecordPlay(ctx, r)
		return err
	}
	progress := func(id int64) error {
		r := connect.NewRequest(&historyv1.UpdateProgressRequest{MediaType: mediatype.Anime, MediaId: id, Episode: 1, WatchDuration: 10, TotalDuration: 100})
		r.Header().Set(MetadataKeyUserID, user.String())
		_, err := api.UpdateProgress(ctx, r)
		return err
	}
	for _, id := range []int64{0, -3} {
		if err := play(id); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("RecordPlay media_id=%d 应 400, 实际 %v", id, err)
		}
		if err := progress(id); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("UpdateProgress media_id=%d 应 400, 实际 %v", id, err)
		}
	}
	if len(repo.rows) != 0 {
		t.Fatalf("被拒的请求不该写库, 实际 %d 行", len(repo.rows))
	}
	if err := play(5); err != nil {
		t.Fatalf("对照: 正常 id 应成功, 实际 %v", err)
	}
	if err := progress(5); err != nil {
		t.Fatalf("对照: 正常 id 应成功, 实际 %v", err)
	}
}

type failingMediaClient struct{}

func (failingMediaClient) BatchGetByType(context.Context, string, []int64) (map[int64]*client.MediaInfo, error) {
	return nil, errors.New("media 挂了")
}

type warnCounter struct{ n int }

func (w *warnCounter) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }
func (w *warnCounter) Handle(context.Context, slog.Record) error    { w.n++; return nil }
func (w *warnCounter) WithAttrs([]slog.Attr) slog.Handler           { return w }
func (w *warnCounter) WithGroup(string) slog.Handler                { return w }

// 拼作品信息失败: 列表与进度照常返回 (不带作品信息), 但要留 WARN。
func Test降级_拼作品信息失败要留痕(t *testing.T) {
	rec := &warnCounter{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })

	repo := newMemRepo()
	svc := NewService(repo, failingMediaClient{}, nil)
	ctx, user := context.Background(), uid(t)
	if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, 1, 1, 10, 100); err != nil {
		t.Fatal(err)
	}
	page, err := svc.List(ctx, user, ListFilter{}, PageRequest{Page: 1, PageSize: 20})
	if err != nil || len(page.Items) != 1 || page.Items[0].MediaInfo != nil {
		t.Fatalf("列表应照常返回 1 条且不带作品信息, 实际 %+v err=%v", page, err)
	}
	if _, err := svc.GetProgress(ctx, user, mediatype.Anime, 1); err != nil {
		t.Fatal(err)
	}
	if rec.n != 2 {
		t.Fatalf("列表与进度各应记一条 WARN, 实际 %d", rec.n)
	}
}

// 下游自己守单页上限: 超过 200 按 200 取 (网关之外的调用方也受约束)。
func Test列表_单页上限(t *testing.T) {
	svc := NewService(newMemRepo(), emptyMediaClient{}, nil)
	page, err := svc.List(context.Background(), uid(t), ListFilter{}, PageRequest{Page: 1, PageSize: 100000})
	if err != nil || page.PageSize != 200 {
		t.Fatalf("单页应截到 200, 实际 %+v err=%v", page, err)
	}
}

// ⭐ 音声: 每集一条 (一个 voice id 就是一部作品, 集号按单集资源的约定记在第 1 集),
// 经接口写进度、读回续播位置、出现在只看音声的历史列表里。
// 阴性对照: 同一个接口对专辑仍回 400 (白名单不是全放开)。
func Test接口_音声记录进度并读回续播位置(t *testing.T) {
	repo := newMemRepo()
	api := NewAPI(NewService(repo, emptyMediaClient{}, nil))
	ctx, user := context.Background(), uid(t)
	withUser := func(r connect.AnyRequest) { r.Header().Set(MetadataKeyUserID, user.String()) }

	play := connect.NewRequest(&historyv1.RecordPlayRequest{MediaType: "voice", MediaId: 604})
	withUser(play)
	if _, err := api.RecordPlay(ctx, play); err != nil {
		t.Fatalf("音声开始播放应能记录, 实际 %v", err)
	}
	upd := connect.NewRequest(&historyv1.UpdateProgressRequest{MediaType: "voice", MediaId: 604, WatchDuration: 900, TotalDuration: 2400})
	withUser(upd)
	got, err := api.UpdateProgress(ctx, upd)
	if err != nil {
		t.Fatalf("音声上报进度应成功, 实际 %v", err)
	}
	if got.Msg.GetIsCompleted() || got.Msg.GetProgressPercent() != 37.5 {
		t.Fatalf("900/2400 应是 37.5%% 且没听完, 实际 %+v", got.Msg)
	}

	pr := connect.NewRequest(&historyv1.GetProgressRequest{MediaType: "voice", MediaId: 604})
	withUser(pr)
	p, err := api.GetProgress(ctx, pr)
	if err != nil || !p.Msg.GetTrackable() {
		t.Fatalf("音声应可记录进度, 实际 %+v err=%v", p, err)
	}
	if it := p.Msg.GetItem(); it.GetWatchDuration() != 900 || it.GetEpisode() != 1 {
		t.Fatalf("续播位置应是第 1 集 900 秒, 实际 %+v", it)
	}

	lr := connect.NewRequest(&historyv1.ListRequest{MediaType: "voice", Page: 1, PageSize: 20})
	withUser(lr)
	l, err := api.List(ctx, lr)
	if err != nil || len(l.Msg.GetPage().GetItems()) != 1 || l.Msg.GetPage().GetItems()[0].GetMediaId() != 604 {
		t.Fatalf("只看音声的历史应有这一条, 实际 %+v err=%v", l, err)
	}

	bad := connect.NewRequest(&historyv1.UpdateProgressRequest{MediaType: "album", MediaId: 1, WatchDuration: 1, TotalDuration: 2})
	withUser(bad)
	if _, err := api.UpdateProgress(ctx, bad); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("对照: 专辑不记历史, 应回 invalid_argument, 实际 %v", err)
	}
}
