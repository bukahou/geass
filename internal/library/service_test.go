package library

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// ---- 假下游 ----

type fakeRepo struct {
	follows []*Follow
	// listTypes 最近一次 ListFollows 收到的类型集合 (nil = 没调过或不过滤)
	listTypes []string
	colls     map[int64]*Collection
	items     map[int64][]*CollectionItem
	updated   map[string]any
	inserted  *Collection
	delCalls  int
	getErr    error // GetCollection 对查得到的片单也报这个错 (模拟没查成)
}

func newRepo() *fakeRepo {
	return &fakeRepo{colls: map[int64]*Collection{}, items: map[int64][]*CollectionItem{}}
}

func (f *fakeRepo) InsertFollow(_ context.Context, x *Follow) error {
	f.follows = append(f.follows, x)
	return nil
}
func (f *fakeRepo) DeleteFollow(context.Context, binuuid.ID, string, int64) (int64, error) {
	return 0, nil
}

// ListFollows 与真实实现一样按类型集合过滤 (空 = 不过滤), 分页与 total 都只算过滤后的。
func (f *fakeRepo) ListFollows(_ context.Context, _ binuuid.ID, types []string, offset, limit int) ([]*Follow, int64, error) {
	f.listTypes = types
	var kept []*Follow
	for _, x := range f.follows {
		if len(types) == 0 || slices.Contains(types, x.MediaType) {
			kept = append(kept, x)
		}
	}
	total := int64(len(kept))
	if offset >= len(kept) {
		return []*Follow{}, total, nil
	}
	return kept[offset:min(offset+limit, len(kept))], total, nil
}
func (f *fakeRepo) SelectFollowedIDs(context.Context, binuuid.ID, string, []int64) ([]int64, error) {
	return nil, nil
}
func (f *fakeRepo) AllFollows(context.Context, binuuid.ID) ([]*Follow, error) { return f.follows, nil }
func (f *fakeRepo) ListCollections(context.Context, binuuid.ID) ([]*Collection, error) {
	out := []*Collection{}
	for _, c := range f.colls {
		out = append(out, c)
	}
	return out, nil
}
func (f *fakeRepo) GetCollection(_ context.Context, _ binuuid.ID, id int64) (*Collection, error) {
	c, ok := f.colls[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return c, f.getErr
}
func (f *fakeRepo) InsertCollection(_ context.Context, c *Collection) error {
	c.ID = 1
	f.inserted = c
	f.colls[1] = c
	return nil
}
func (f *fakeRepo) UpdateCollection(_ context.Context, _ binuuid.ID, _ int64, fields map[string]any) (int64, error) {
	f.updated = fields
	return 1, nil
}
func (f *fakeRepo) DeleteCollection(context.Context, binuuid.ID, int64) (int64, error) {
	f.delCalls++
	return 1, nil
}

// ⚠️ 忠实于真实仓储: types 非空时按类型过滤 —— 替身忽略它就验不出领域过滤 (见 feedback: 测试替身必须忠实)
func keepTypes(items []*CollectionItem, types []string) []*CollectionItem {
	if len(types) == 0 {
		return items
	}
	var out []*CollectionItem
	for _, it := range items {
		if slices.Contains(types, it.MediaType) {
			out = append(out, it)
		}
	}
	return out
}
func (f *fakeRepo) ListItems(_ context.Context, id int64, types []string, _, _ int) ([]*CollectionItem, int64, error) {
	v := keepTypes(f.items[id], types)
	return v, int64(len(v)), nil
}
func (f *fakeRepo) PreviewItems(_ context.Context, ids []int64, per int, types []string) (map[int64][]*CollectionItem, error) {
	out := map[int64][]*CollectionItem{}
	for _, id := range ids {
		v := keepTypes(f.items[id], types)
		if len(v) > per {
			v = v[:per]
		}
		out[id] = v
	}
	return out, nil
}
func (f *fakeRepo) CountItems(_ context.Context, ids []int64, types []string) (map[int64]int, error) {
	out := map[int64]int{}
	for _, id := range ids {
		out[id] = len(keepTypes(f.items[id], types))
	}
	return out, nil
}
func (f *fakeRepo) InsertItem(_ context.Context, it *CollectionItem) error {
	f.items[it.CollectionID] = append(f.items[it.CollectionID], it)
	return nil
}
func (f *fakeRepo) DeleteItem(context.Context, int64, string, int64) (int64, error) { return 1, nil }
func (f *fakeRepo) CollectionsContaining(_ context.Context, ids []int64, mt string, mediaID int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	for _, id := range ids {
		for _, it := range f.items[id] {
			if it.MediaType == mt && it.MediaID == mediaID {
				out[id] = true
			}
		}
	}
	return out, nil
}

type fakeEpisodes struct {
	m   map[string]map[int64]int32
	at  map[string]map[int64]string
	err error
}

func (f fakeEpisodes) LatestEpisodes(_ context.Context, mt string, _ []int64) (map[int64]MediaMeta, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := map[int64]MediaMeta{}
	for id, ep := range f.m[mt] {
		meta := MediaMeta{LatestEpisode: ep}
		if f.at != nil {
			meta.UpdatedAt = f.at[mt][id]
		}
		out[id] = meta
	}
	return out, nil
}

type fakeWatched struct {
	m   map[string]map[int64]int32
	err error
}

func (f fakeWatched) WatchedEpisodes(_ context.Context, mt string, _ []int64) (map[int64]int32, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.m[mt], nil
}

func uid(t *testing.T) binuuid.ID {
	t.Helper()
	id, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// ===== 追番 =====

// ⛔ 电影/专辑没有"下一集" —— 让它追进去会造出一个静默失效的按钮:
// 案头的"更新了"永远不会为它出现任何东西。
// 私密类型 (av / 里番 / 3D / 短剧) 只收藏不追。
func Test追番_不可追的类型被拒(t *testing.T) {
	repo := newRepo()
	s := NewLibraryService(repo, nil, nil, nil)
	for _, mt := range []string{"movie", "album", "voice", "av", "ura_anime", "threed", "clip"} {
		if err := s.Follow(context.Background(), uid(t), mt, 1); !errors.Is(err, ErrNotFollowable) {
			t.Fatalf("%s 应被拒, 实际 %v", mt, err)
		}
	}
	if len(repo.follows) != 0 {
		t.Fatalf("被拒的不该写进去, 实际写了 %+v", repo.follows)
	}
	// 对照: 动画 / 剧集必须能追 —— 否则上面的拒绝可能只是因为"全都拒"。
	for _, mt := range []string{"anime", "drama"} {
		if err := s.Follow(context.Background(), uid(t), mt, 1); err != nil {
			t.Fatalf("%s 应可追, 实际 %v", mt, err)
		}
	}
	if err := s.Follow(context.Background(), uid(t), "不存在", 1); !errors.Is(err, ErrBadMediaType) {
		t.Fatal("非法类型应报 ErrBadMediaType")
	}
}

// ===== "更新了" =====

// ⭐ 这是 library 存在的核心理由: "什么算更新"是业务规则, 在这里而不在网关。
func Test更新_只报出了新集的(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{
		{MediaType: "anime", MediaID: 1}, // 看到 7, 最新 8 → 新 1
		{MediaType: "anime", MediaID: 2}, // 看到 12, 最新 12 → 无
		{MediaType: "anime", MediaID: 3}, // 没看过, 最新 3 → 新 3
		{MediaType: "drama", MediaID: 9}, // 看到 5, 最新 4 (下架/数据回退) → 无
	}
	s := NewLibraryService(repo,
		fakeEpisodes{m: map[string]map[int64]int32{
			"anime": {1: 8, 2: 12, 3: 3}, "drama": {9: 4},
		}},
		fakeWatched{m: map[string]map[int64]int32{
			"anime": {1: 7, 2: 12}, "drama": {9: 5},
		}}, nil)

	got, err := s.ListFollowUpdates(context.Background(), uid(t), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("期望 2 部有更新, 实际 %d: %+v", len(got), got)
	}
	// ⚠️ 顺序固定: 新集数多的在前 —— ⛔ map 迭代顺序随机, 不排的话每次刷新都不同。
	if got[0].Media.MediaID != 3 || got[0].NewCount != 3 {
		t.Fatalf("第一条应是 id=3 新 3 集, 实际 %+v", got[0])
	}
	if got[1].Media.MediaID != 1 || got[1].NewCount != 1 {
		t.Fatalf("第二条应是 id=1 新 1 集, 实际 %+v", got[1])
	}
}

// ⭐ 追了但从没看过 → 也算"有更新"。那正是最该被提醒的情况。
func Test更新_没看过的也报(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{{MediaType: "anime", MediaID: 1}}
	s := NewLibraryService(repo,
		fakeEpisodes{m: map[string]map[int64]int32{"anime": {1: 5}}},
		fakeWatched{m: map[string]map[int64]int32{"anime": {}}}, nil)
	got, _ := s.ListFollowUpdates(context.Background(), uid(t), nil, 0)
	if len(got) != 1 || got[0].NewCount != 5 {
		t.Fatalf("追了没看过应报 5 集全新, 实际 %+v", got)
	}
}

// ⚠️ history 挂了时【当作没看过】而不是整段消失 ——
// 少一段案头内容是用户看得见的损失; 多提醒几部只是噪声。
func Test更新_history失败时降级而非消失(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{{MediaType: "anime", MediaID: 1}}
	s := NewLibraryService(repo,
		fakeEpisodes{m: map[string]map[int64]int32{"anime": {1: 8}}},
		fakeWatched{err: errors.New("history 挂了")}, nil)
	got, err := s.ListFollowUpdates(context.Background(), uid(t), nil, 0)
	if err != nil {
		t.Fatalf("history 失败不该让整个请求失败: %v", err)
	}
	if len(got) != 1 || got[0].NewCount != 8 {
		t.Fatalf("应降级成'没看过', 实际 %+v", got)
	}
	if !got[0].WatchedUnknown {
		t.Fatalf("取不到已看集数时应标 WatchedUnknown, 实际 %+v", got[0])
	}
}

// typeFailWatched 只有指定类型取已看集数失败。
type typeFailWatched struct {
	fakeWatched
	failType string
}

func (f typeFailWatched) WatchedEpisodes(ctx context.Context, mt string, ids []int64) (map[int64]int32, error) {
	if mt == f.failType {
		return nil, errors.New("history 挂了")
	}
	return f.fakeWatched.WatchedEpisodes(ctx, mt, ids)
}

// 已看集数未知的那一类排在已知的后面, 彼此按最新集号排 —— ⛔ 按 0 算出来的新集数不能决定排序。
// 已知的那一类不带 WatchedUnknown (对照)。
func Test更新_已看集数未知的排在后面(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{
		{MediaType: "anime", MediaID: 1}, {MediaType: "anime", MediaID: 2}, {MediaType: "drama", MediaID: 9},
	}
	s := NewLibraryService(repo,
		fakeEpisodes{m: map[string]map[int64]int32{"anime": {1: 8, 2: 20}, "drama": {9: 3}}},
		typeFailWatched{fakeWatched: fakeWatched{m: map[string]map[int64]int32{"drama": {9: 1}}}, failType: "anime"}, nil)
	got, err := s.ListFollowUpdates(context.Background(), uid(t), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		id      int64
		unknown bool
	}{{9, false}, {2, true}, {1, true}}
	if len(got) != len(want) {
		t.Fatalf("期望 %d 条, 实际 %+v", len(want), got)
	}
	for i, w := range want {
		if got[i].Media.MediaID != w.id || got[i].WatchedUnknown != w.unknown {
			t.Fatalf("第 %d 条期望 id=%d unknown=%v, 实际 %+v", i, w.id, w.unknown, got)
		}
	}
}

// ⭐ 某一类取不到最新集数: 其余类照报, 该类省略 (⛔ 不编造更新);
// 一条都报不出时是「不知道」, 要返回那次失败 —— ⛔ 不答成「没有更新」。
func Test更新_media失败时该类型省略_一条都没有就报错(t *testing.T) {
	down := errors.New("media 挂了")
	list := func(follows []*Follow, eps EpisodeSource) ([]FollowUpdate, error) {
		repo := newRepo()
		repo.follows = follows
		return NewLibraryService(repo, eps, fakeWatched{}, nil).ListFollowUpdates(context.Background(), uid(t), nil, 0)
	}
	anime, drama := &Follow{MediaType: "anime", MediaID: 1}, &Follow{MediaType: "drama", MediaID: 2}

	partial := perTypeEpisodes{"anime": {err: down}, "drama": {m: map[string]map[int64]int32{"drama": {2: 5}}}}
	if got, err := list([]*Follow{anime, drama}, partial); err != nil || len(got) != 1 || got[0].Media.MediaType != "drama" {
		t.Errorf("一类失败时其余照报, 实际 %+v err=%v", got, err)
	}
	if got, err := list([]*Follow{anime}, fakeEpisodes{err: down}); !errors.Is(err, down) {
		t.Errorf("一条都报不出时应返回那次失败, 实际 %+v err=%v", got, err)
	}
	if got, err := list([]*Follow{anime}, fakeEpisodes{}); err != nil || len(got) != 0 {
		t.Errorf("对照: 都查成了、真的没有更新照旧是空, 实际 %+v err=%v", got, err)
	}
}

// perTypeEpisodes 各类型各自的假集数来源。
type perTypeEpisodes map[string]fakeEpisodes

func (p perTypeEpisodes) LatestEpisodes(ctx context.Context, mt string, ids []int64) (map[int64]MediaMeta, error) {
	return p[mt].LatestEpisodes(ctx, mt, ids)
}

// ===== 片单 =====

// ⛔ auto 片单的成员是算出来的, 不能改名/删除/增删成员。
func Test片单_内置片单不可改(t *testing.T) {
	repo := newRepo()
	s := NewLibraryService(repo, nil, nil, nil)
	u := uid(t)
	// ⭐ 用真实的内置 id (负数) —— 它们不在库里, 所以必须在【查库之前】就被挡住,
	// ⛔ 否则会退化成"片单不存在", 而那个错误说不清真正的原因。
	auto := AutoIDFollowing

	if _, err := s.UpdateCollection(context.Background(), u, auto, "改个名"); !errors.Is(err, ErrAutoImmutable) {
		t.Fatalf("改名应被拒, 实际 %v", err)
	}
	if err := s.DeleteCollection(context.Background(), u, auto); !errors.Is(err, ErrAutoImmutable) {
		t.Fatalf("删除应被拒, 实际 %v", err)
	}
	if err := s.AddItem(context.Background(), u, auto, "anime", 1); !errors.Is(err, ErrAutoImmutable) {
		t.Fatalf("加成员应被拒, 实际 %v", err)
	}
	if err := s.RemoveItem(context.Background(), u, auto, "anime", 1); !errors.Is(err, ErrAutoImmutable) {
		t.Fatalf("删成员应被拒, 实际 %v", err)
	}
	if repo.delCalls != 0 {
		t.Fatal("被拒的删除不该打到 repository")
	}
	// ⭐ 内置片单【打得开】—— 这正是上一版做不到的事 (id=0 是非法请求)。
	v, items, _, err := s.GetCollection(context.Background(), u, auto, nil, 1, 10)
	if err != nil {
		t.Fatalf("内置片单应能打开, 实际 %v", err)
	}
	if v.Kind != KindAuto || items == nil {
		t.Fatalf("内置片单应返回 auto 视图与成员列表, 实际 %+v", v)
	}

	// 对照: 手建片单这四件事都能做 —— 否则上面的拒绝可能只是"什么都不让做"。
	repo.colls[8] = &Collection{ID: 8, Kind: KindManual, Name: "周末一口气"}
	if _, err := s.UpdateCollection(context.Background(), u, 8, "改名"); err != nil {
		t.Fatalf("对照失败: 手建片单应可改名, 实际 %v", err)
	}
	if err := s.AddItem(context.Background(), u, 8, "anime", 1); err != nil {
		t.Fatalf("对照失败: 手建片单应可加成员, 实际 %v", err)
	}
}

func Test片单_名字校验(t *testing.T) {
	s := NewLibraryService(newRepo(), nil, nil, nil)
	u := uid(t)
	if _, err := s.CreateCollection(context.Background(), u, "   "); !errors.Is(err, ErrEmptyName) {
		t.Fatalf("空名应被拒, 实际 %v", err)
	}
	if _, err := s.CreateCollection(context.Background(), u, strings.Repeat("字", MaxNameLen+1)); !errors.Is(err, ErrNameTooLong) {
		t.Fatalf("超长名应被拒, 实际 %v", err)
	}
	// ⚠️ 按字符算而不是字节: 恰好上限的全中文名 (字节数是 3 倍) 必须通过。
	ok := strings.Repeat("字", MaxNameLen)
	if len(ok) <= MaxNameLen {
		t.Fatal("对照失败: 用例字节数没超过字符上限, 测不出这件事")
	}
	if _, err := s.CreateCollection(context.Background(), u, ok); err != nil {
		t.Fatalf("恰好 %d 个中文字应通过, 实际 %v", MaxNameLen, err)
	}
}

// ⭐ 内置片单不入库 —— 每个用户都有, 建行只会让表凭空多出 N×用户数 行,
// 而且新用户注册时还要记得补。
func Test片单_内置片单排在最前且不入库(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{{MediaType: "anime", MediaID: 1}}
	repo.colls[5] = &Collection{ID: 5, Kind: KindManual, Name: "手建的"}
	s := NewLibraryService(repo, nil, nil, nil)

	got, err := s.ListCollections(context.Background(), uid(t), "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].Kind != KindAuto {
		t.Fatalf("内置片单应排最前, 实际 %+v", got)
	}
	// ⭐⭐ id 必须【唯一且可寻址】—— 2026-09-08 iOS 评审打出来的缺陷:
	// 原本两个内置片单 id 都是 0, 于是 GET /me/collections/0 在契约上非法
	// (内置片单点不开), 且任何按 id 建索引的客户端都会丢项
	// (SwiftUI 的 ForEach(id:) 直接报 "ID 0 occurs multiple times")。
	seen := map[int64]bool{}
	for _, c := range got {
		if seen[c.ID] {
			t.Fatalf("id %d 重复 —— 按 id 建索引的客户端会丢项或错乱", c.ID)
		}
		seen[c.ID] = true
	}
	if got[0].ID >= 0 {
		t.Fatalf("内置片单应有固定负 id (自增主键从 1 开始, 永不相撞), 实际 %d", got[0].ID)
	}
	if repo.inserted != nil {
		t.Fatal("⛔ 内置片单不该被写进 collections 表")
	}
	// "在追" 的数量应等于 follows 的数量
	if got[0].ItemCount != 1 {
		t.Fatalf("『在追』的数量应是 1, 实际 %d", got[0].ItemCount)
	}
}

// ⭐ latestAt 供客户端渲染"今天 / 昨天"。
// ⚠️ 里番的下游记录没有 updated_at ⇒ 该类型上必须【缺失】而不是零值时间,
// ⛔ 零值会被渲染成 1970 年, 比没有更糟。
func Test更新_带出更新时间且缺失时为空(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{
		{MediaType: "anime", MediaID: 1},
		{MediaType: "ura_anime", MediaID: 2},
	}
	s := NewLibraryService(repo,
		fakeEpisodes{
			m:  map[string]map[int64]int32{"anime": {1: 8}, "ura_anime": {2: 3}},
			at: map[string]map[int64]string{"anime": {1: "2026-09-08T12:00:00Z"}},
		},
		fakeWatched{}, nil)

	got, err := s.ListFollowUpdates(context.Background(), uid(t), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	byType := map[string]FollowUpdate{}
	for _, u := range got {
		byType[u.Media.MediaType] = u
	}
	if byType["anime"].LatestAt == "" {
		t.Fatal("anime 有 updated_at, 应带出 latestAt")
	}
	if byType["ura_anime"].LatestAt != "" {
		t.Fatalf("里番没有 updated_at, latestAt 应为空, 实际 %q", byType["ura_anime"].LatestAt)
	}
}

// ⭐ 领域过滤 (2026-10-11): 只要公开类型时, 私密类型的追番即使有新集也不报 —— 公开的首页 / 在追角标不露私密作品。
func Test更新_按类型集合过滤(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{{MediaType: "anime", MediaID: 1}, {MediaType: "drama", MediaID: 2}}
	s := NewLibraryService(repo,
		fakeEpisodes{m: map[string]map[int64]int32{"anime": {1: 5}, "drama": {2: 3}}},
		fakeWatched{m: map[string]map[int64]int32{}}, nil)
	got, _ := s.ListFollowUpdates(context.Background(), uid(t), []string{"anime", "movie"}, 0)
	if len(got) != 1 || got[0].Media.MediaType != "anime" {
		t.Fatalf("只要 anime/movie 时应只报 anime, 实际 %+v", got)
	}
	// 阳性对照: 不过滤时两部都报 (否则上面可能是 drama 本来就没被算出更新)
	if all, _ := s.ListFollowUpdates(context.Background(), uid(t), nil, 0); len(all) != 2 {
		t.Fatalf("不过滤时应报 2 部, 实际 %+v", all)
	}
}

type listFavs []MediaRef

func (f listFavs) ListFavorites(context.Context, int) ([]MediaRef, error) { return f, nil }

// ⭐⭐ 内容领域 (2026-10-11 用户裁定 片单 A): 片单只算领域内的成员 —— 计数、预览、内置片单都一样;
// 成员全在领域外的手建片单整条不出现 (公开页上看不到私密片单, 私密领域里才看得到)。
func Test片单_按领域过滤成员(t *testing.T) {
	public := []string{"anime", "drama", "movie", "album"}
	private := []string{"av", "ura_anime", "threed", "clip"}
	repo := newRepo()
	repo.colls[5] = &Collection{ID: 5, Kind: KindManual, Name: "混合"}
	repo.colls[6] = &Collection{ID: 6, Kind: KindManual, Name: "全私密"}
	repo.colls[7] = &Collection{ID: 7, Kind: KindManual, Name: "空的"}
	repo.items[5] = []*CollectionItem{{CollectionID: 5, MediaType: "av", MediaID: 1}, {CollectionID: 5, MediaType: "anime", MediaID: 2}}
	repo.items[6] = []*CollectionItem{{CollectionID: 6, MediaType: "av", MediaID: 3}}
	s := NewLibraryService(repo, nil, nil, listFavs{{MediaType: "av", MediaID: 9}, {MediaType: "anime", MediaID: 8}})
	byName := func(vs []CollectionView) map[string]CollectionView {
		m := map[string]CollectionView{}
		for _, v := range vs {
			m[v.Name] = v
		}
		return m
	}

	pub, err := s.ListCollections(context.Background(), uid(t), "", public, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := byName(pub)
	if v := m["混合"]; v.ItemCount != 1 || len(v.Preview) != 1 || v.Preview[0].MediaType != "anime" {
		t.Fatalf("公开: 混合片单应只算 anime (1 部, 预览 1 张), 实际 %+v", v)
	}
	if _, ok := m["全私密"]; ok {
		t.Fatalf("公开: 成员全是私密的片单不应出现")
	}
	if _, ok := m["空的"]; !ok {
		t.Fatalf("公开: 真正空的片单照常出现 (阳性对照: 不是把空片单一并滤掉了)")
	}
	if v := m["我的收藏"]; v.ItemCount != 1 {
		t.Fatalf("公开: 内置「我的收藏」应只算 anime 1 部, 实际 %d", v.ItemCount)
	}

	priv, _ := s.ListCollections(context.Background(), uid(t), "", private, nil)
	m = byName(priv)
	if v, ok := m["全私密"]; !ok || v.ItemCount != 1 {
		t.Fatalf("私密: 全私密片单应出现且 1 部, 实际 %+v ok=%v", v, ok)
	}
	if v := m["混合"]; v.ItemCount != 1 || v.Preview[0].MediaType != "av" {
		t.Fatalf("私密: 混合片单应只算 av, 实际 %+v", v)
	}

	// 详情: 成员与数量同一口径
	v, items, total, err := s.GetCollection(context.Background(), uid(t), 5, public, 1, 10)
	if err != nil || total != 1 || len(items) != 1 || items[0].MediaType != "anime" || v.ItemCount != 1 {
		t.Fatalf("公开详情: 应只有 anime 1 部, 实际 total=%d items=%+v count=%d err=%v", total, items, v.ItemCount, err)
	}
	if _, items, _, _ := s.GetCollection(context.Background(), uid(t), AutoIDFavorites, private, 1, 10); len(items) != 1 || items[0].MediaType != "av" {
		t.Fatalf("私密: 内置「我的收藏」详情应只有 av, 实际 %+v", items)
	}
}

// 追番 / 加入片单缺作品 id (落成 0) 或给负数时报 ErrBadMediaID, ⛔ 不写库; 正常 id 照常 (对照)。
func Test写入_缺作品id被拒(t *testing.T) {
	repo := newRepo()
	s := NewLibraryService(repo, nil, nil, nil)
	ctx, user := context.Background(), uid(t)
	repo.colls[1] = &Collection{ID: 1, UserID: user, Kind: KindManual, Name: "片单"}

	for _, id := range []int64{0, -2} {
		if err := s.Follow(ctx, user, "anime", id); !errors.Is(err, ErrBadMediaID) {
			t.Errorf("Follow id=%d 应报 ErrBadMediaID, 实际 %v", id, err)
		}
		if err := s.AddItem(ctx, user, 1, "anime", id); !errors.Is(err, ErrBadMediaID) {
			t.Errorf("AddItem id=%d 应报 ErrBadMediaID, 实际 %v", id, err)
		}
	}
	if len(repo.follows) != 0 || len(repo.items[1]) != 0 {
		t.Fatalf("被拒的请求不该写库, follows=%d items=%d", len(repo.follows), len(repo.items[1]))
	}
	if err := s.Follow(ctx, user, "anime", 3); err != nil {
		t.Fatalf("对照: 正常 id 应能追, 实际 %v", err)
	}
	if err := s.AddItem(ctx, user, 1, "anime", 3); err != nil {
		t.Fatalf("对照: 正常 id 应能加入片单, 实际 %v", err)
	}
}

type warnTally struct{ n int }

func (w *warnTally) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }
func (w *warnTally) Handle(context.Context, slog.Record) error    { w.n++; return nil }
func (w *warnTally) WithAttrs([]slog.Attr) slog.Handler           { return w }
func (w *warnTally) WithGroup(string) slog.Handler                { return w }

// 「更新了」的两处降级 (取已看集数失败按没看过、取最新集数失败该类型不报) 都要留 WARN; 都成功时不记 (对照)。
func Test更新_降级要留痕(t *testing.T) {
	rec := &warnTally{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })

	repo := newRepo()
	repo.follows = []*Follow{{MediaType: "anime", MediaID: 1}}
	ok := fakeEpisodes{m: map[string]map[int64]int32{"anime": {1: 8}}}

	if _, err := NewLibraryService(repo, ok, fakeWatched{err: errors.New("history 挂了")}, nil).ListFollowUpdates(context.Background(), uid(t), nil, 0); err != nil {
		t.Fatal(err)
	}
	if rec.n != 1 {
		t.Fatalf("取已看集数失败应记一条 WARN, 实际 %d", rec.n)
	}
	rec.n = 0
	if _, err := NewLibraryService(repo, ok, fakeWatched{}, nil).ListFollowUpdates(context.Background(), uid(t), nil, 0); err != nil {
		t.Fatal(err)
	}
	if rec.n != 0 {
		t.Fatalf("都成功时不该记 WARN, 实际 %d", rec.n)
	}
}

// ⭐ 音声能加入片单 (片单成员与收藏同一套类型), 按领域取私密成员时出现; 但不可追 (单集资源没有"下一集")。
// 阴性对照: 公开领域里看不到它 (片单 A: 片单的公开视图只算公开作品)。
func Test片单_音声可加入但不可追(t *testing.T) {
	repo := newRepo()
	s := NewLibraryService(repo, nil, nil, nil)
	ctx, user := context.Background(), uid(t)
	repo.colls[1] = &Collection{ID: 1, UserID: user, Kind: KindManual, Name: "片单"}

	if err := s.AddItem(ctx, user, 1, "voice", 604); err != nil {
		t.Fatalf("音声应能加入片单, 实际 %v", err)
	}
	if err := s.Follow(ctx, user, "voice", 604); !errors.Is(err, ErrNotFollowable) {
		t.Fatalf("音声是单集资源, 追它应报 ErrNotFollowable, 实际 %v", err)
	}
	_, items, total, err := s.GetCollection(ctx, user, 1, []string{"av", "ura_anime", "threed", "clip", "voice"}, 1, 10)
	if err != nil || total != 1 || len(items) != 1 || items[0].MediaType != "voice" || items[0].MediaID != 604 {
		t.Fatalf("私密领域的片单详情应有这一集音声, 实际 total=%d items=%+v err=%v", total, items, err)
	}
	if _, items, _, _ := s.GetCollection(ctx, user, 1, []string{"anime", "drama", "movie", "album"}, 1, 10); len(items) != 0 {
		t.Fatalf("公开领域不该出现音声, 实际 %+v", items)
	}
}

// ⭐ 规则收紧前追的私密类型 (遗留记录) 不再出现在任何从 follows 派生的清单里: 在追列表 (分页与 total)、
// 更新了、内置「在追」片单。⛔ 不删数据; 取消追照常成功 (Unfollow 不要求可追)。
// 阳性对照: 假仓储把五行全返回 —— 过滤发生在业务层, 去掉过滤这条测试就红。
func Test追番_不可追类型的遗留记录不列(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{
		{MediaType: "anime", MediaID: 1}, {MediaType: "ura_anime", MediaID: 2}, {MediaType: "threed", MediaID: 3},
		{MediaType: "clip", MediaID: 4}, {MediaType: "drama", MediaID: 5},
	}
	latest := map[string]map[int64]int32{"anime": {1: 3}, "ura_anime": {2: 1}, "threed": {3: 2}, "clip": {4: 1}, "drama": {5: 4}}
	s := NewLibraryService(repo, fakeEpisodes{m: latest}, fakeWatched{m: map[string]map[int64]int32{}}, nil)
	ctx, user := context.Background(), uid(t)
	typesOf := func(fs []*Follow) []string {
		out := []string{}
		for _, f := range fs {
			out = append(out, f.MediaType)
		}
		slices.Sort(out)
		return out
	}

	rows, total, err := s.ListFollows(ctx, user, nil, 1, 20)
	if err != nil || total != 2 || !slices.Equal(typesOf(rows), []string{"anime", "drama"}) {
		t.Fatalf("在追 (全部): 应只有 anime / drama, total 2, 实际 %v total=%d err=%v", typesOf(rows), total, err)
	}
	rows, total, err = s.ListFollows(ctx, user, []string{"av", "ura_anime", "threed", "clip", "voice"}, 1, 20)
	if err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("在追 (私密领域): 应为空, 实际 %v total=%d err=%v", typesOf(rows), total, err)
	}
	rows, total, _ = s.ListFollows(ctx, user, []string{"anime", "ura_anime"}, 1, 20)
	if total != 1 || !slices.Equal(typesOf(rows), []string{"anime"}) || !slices.Equal(repo.listTypes, []string{"anime"}) {
		t.Fatalf("在追 (anime + ura_anime): 应只查 anime, 实际 %v total=%d 查的类型 %v", typesOf(rows), total, repo.listTypes)
	}

	ups, err := s.ListFollowUpdates(ctx, user, nil, 0)
	if err != nil || len(ups) != 2 {
		t.Fatalf("更新了: 应只有 anime / drama 两部, 实际 %+v err=%v", ups, err)
	}
	for _, u := range ups {
		if !IsFollowable(u.Media.MediaType) {
			t.Errorf("更新了里出现了不可追的 %+v", u.Media)
		}
	}

	views, err := s.ListCollections(ctx, user, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range views {
		if v.AutoKey != nil && *v.AutoKey == AutoFollowing && v.ItemCount != 2 {
			t.Errorf("内置「在追」片单应只算 2 部, 实际 %d (%+v)", v.ItemCount, v.Preview)
		}
	}
	_, items, n, err := s.GetCollection(ctx, user, AutoIDFollowing, nil, 1, 10)
	if err != nil || n != 2 || len(items) != 2 {
		t.Fatalf("内置「在追」片单详情应只有 2 部, 实际 %+v n=%d err=%v", items, n, err)
	}

	if err := s.Unfollow(ctx, user, "ura_anime", 2); err != nil {
		t.Fatalf("遗留记录照常能取消追, 实际 %v", err)
	}
	if len(repo.follows) != 5 {
		t.Fatalf("列表过滤不该删数据, 实际剩 %d 行", len(repo.follows))
	}
}

// ⭐ 片单取不到: 「没有 (或不是你的)」→ ErrNotFound; 「没查成」原样返回, ⛔ 不说成「片单不存在」。
// 打开 / 改名 / 删除 / 加一部 / 移出一部 五条路都要分得开。
func Test片单_没有与没查成分得开(t *testing.T) {
	down := errors.New("假故障")
	for _, c := range []struct {
		name string
		id   int64
		want error
	}{{"没有这个片单", 404, ErrNotFound}, {"没查成", 5, down}} {
		r := newRepo()
		r.colls[5] = &Collection{ID: 5, Kind: KindManual}
		r.getErr = down
		s := NewLibraryService(r, nil, nil, nil)
		ctx, u := context.Background(), uid(t)
		_, _, _, open := s.GetCollection(ctx, u, c.id, nil, 1, 10)
		_, rename := s.UpdateCollection(ctx, u, c.id, "新名字")
		for op, err := range map[string]error{
			"打开": open, "改名": rename,
			"加一部": s.AddItem(ctx, u, c.id, "anime", 1), "移出一部": s.RemoveItem(ctx, u, c.id, "anime", 1),
		} {
			if !errors.Is(err, c.want) {
				t.Errorf("%s · %s: 应为 %v, 实际 %v", c.name, op, c.want, err)
			}
		}
	}
}
