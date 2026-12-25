package library

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 业务错误 —— api 层据此映射 Connect 错误码。
var (
	// ErrNotFound 找不到, 或者【不属于调用者】。
	// ⚠️ 两者刻意同一个错误: 片单 id 是自增的, 分开返回就能靠状态码枚举出
	// 哪些 id 存在, 而"某人有几个片单"本身就是隐私。
	ErrNotFound = errors.New("片单不存在")
	// ErrAutoImmutable auto 片单不可改。
	ErrAutoImmutable = errors.New("内置片单不能改名、删除或增删成员")
	ErrBadMediaType  = errors.New("媒体类型不在白名单")
	ErrNotFollowable = errors.New("这个类型不能追")
	// ErrBadMediaID 写入时作品 id 缺失 (落成 0) 或为负 —— ⛔ 不按零值写进库。
	ErrBadMediaID = errors.New("作品 id 必须为正整数")
	ErrEmptyName  = errors.New("片单名不能为空")
	// ErrMediaOutOfTypes 查片单归属的作品类型不在这次的类型集合里 —— 列表不算这类成员, 归属也不回答。
	ErrMediaOutOfTypes = errors.New("这部作品的类型不在片单的类型范围内, 不能查片单归属")
	ErrNameTooLong     = fmt.Errorf("片单名超过 %d 字", MaxNameLen)
	// ErrBadItemPosition 翻页位置不是列表给出来的那种 (类型不认识、作品 id 不是正整数、没有或离谱的加入时间)。
	ErrBadItemPosition = errors.New("片单的翻页位置无效")
	// ErrBadFollowPosition 同 ErrBadItemPosition, 在追列表用。
	ErrBadFollowPosition = errors.New("在追列表的翻页位置无效")
)

// MediaMeta 一部作品的轻量元信息。
type MediaMeta struct {
	LatestEpisode int32
	// UpdatedAt 站内该作品最后一次更新的时间 (RFC3339); 取不到为空串。
	// ⚠️ 它是作品记录的 updated_at, ⛔ 不是逐集的上架时间。
	UpdatedAt string
}

// EpisodeSource 供 library 查"站内最新第几集"。由 media 客户端实现。
//
// ⚠️ 在这里【重新声明】而不是 import media 的包: 依赖方向单向,
// 而且这样单测给个假实现就够。
type EpisodeSource interface {
	// LatestEpisodes 批量取每部作品的集数与更新时间。查不到的 key 缺失, ⛔ 不报错。
	LatestEpisodes(ctx context.Context, mediaType string, ids []int64) (map[int64]MediaMeta, error)
}

// WatchedSource 供 library 查"我看到第几集"。由 history 客户端实现。
type WatchedSource interface {
	// WatchedEpisodes 批量取已看到的最大集号。没看过的 key 缺失。
	WatchedEpisodes(ctx context.Context, mediaType string, ids []int64) (map[int64]int32, error)
}

// FavoriteSource 供 auto 片单"我的收藏"取成员。
type FavoriteSource interface {
	ListFavorites(ctx context.Context, limit int) ([]MediaRef, error)
}

// MediaRef 作品坐标 (service 层视图)。
type MediaRef struct {
	MediaType string
	MediaID   int64
}

// CollectionView 是 service 层对外的片单视图。
type CollectionView struct {
	*Collection
	ItemCount int
	Preview   []MediaRef
	// ContainsMedia 有没有收这部作品 (ListCollections 带了 contains 时); nil = 没问或内置片单。
	ContainsMedia *bool
	// allRefs 仅内置片单有 —— 它的成员是算出来的, 顺手带出来免得再算一次。
	allRefs []MediaRef
}

// FollowUpdate 一部"出了新集"的作品。
type FollowUpdate struct {
	Media    MediaRef
	Watched  int32
	Latest   int32
	NewCount int32
	// LatestAt 站内该作品最后一次更新的时间 (RFC3339); 取不到为空串。
	LatestAt string
	// WatchedUnknown 这一次取不到已看集数: Watched 按 0、NewCount = Latest 填 (为兼容), 都不是事实。
	WatchedUnknown bool
}

// FollowUpdates 「更新了」的一次回答。
type FollowUpdates struct {
	Items []FollowUpdate
	// FailedTypes 这次没取到最新集数的类型: Items 里没有它们, ⛔ 不等于它们没有更新。
	FailedTypes []string
}

// CollectionList 片单列表的一次回答。
type CollectionList struct {
	Items []CollectionView
	// FailedAutoKeys 这次没算出来的内置片单: Items 里没有它们, 但它们存在。
	FailedAutoKeys []string
}

// Service 是 library 的业务层。
type Service interface {
	Follow(ctx context.Context, userID binuuid.ID, mt string, id int64) error
	Unfollow(ctx context.Context, userID binuuid.ID, mt string, id int64) error
	ListFollows(ctx context.Context, userID binuuid.ID, mediaTypes []string, pg ListPage) (*FollowList, error)
	CheckFollows(ctx context.Context, userID binuuid.ID, mt string, ids []int64) ([]int64, error)
	// ListFollowUpdates mediaTypes 为空 = 全部类型
	ListFollowUpdates(ctx context.Context, userID binuuid.ID, mediaTypes []string, limit int) (FollowUpdates, error)

	// ListCollections domain = video / music (哪个页面); types = 内容领域的类型集合 (公开 / 私密, 空 = 不过滤);
	// contains 非 nil 时同时回答各手建片单有没有收这部作品 (CollectionView.ContainsMedia)
	ListCollections(ctx context.Context, userID binuuid.ID, domain string, types []string, contains *MediaRef) (CollectionList, error)
	CreateCollection(ctx context.Context, userID binuuid.ID, name string) (*CollectionView, error)
	GetCollection(ctx context.Context, userID binuuid.ID, id int64, types []string, pg ListPage) (*CollectionDetail, error)
	UpdateCollection(ctx context.Context, userID binuuid.ID, id int64, name string) (*CollectionView, error)
	DeleteCollection(ctx context.Context, userID binuuid.ID, id int64) error
	AddItem(ctx context.Context, userID binuuid.ID, id int64, mt string, mediaID int64) error
	RemoveItem(ctx context.Context, userID binuuid.ID, id int64, mt string, mediaID int64) error
}

type service struct {
	repo     Repository
	episodes EpisodeSource
	watched  WatchedSource
	favs     FavoriteSource
}

// NewLibraryService 构造业务层。
func NewLibraryService(repo Repository, ep EpisodeSource, w WatchedSource, f FavoriteSource) Service {
	return &service{repo: repo, episodes: ep, watched: w, favs: f}
}

// ---- 追番 ----

func (s *service) Follow(ctx context.Context, userID binuuid.ID, mt string, id int64) error {
	if !IsValidMediaType(mt) {
		return ErrBadMediaType
	}
	// ⛔ 电影/专辑没有"下一集"—— 让它写进去会造出一个静默失效的按钮:
	// 追了之后案头的"更新了"永远不为它出现任何东西。
	if !IsFollowable(mt) {
		return ErrNotFollowable
	}
	if id <= 0 {
		return ErrBadMediaID
	}
	return s.repo.InsertFollow(ctx, &Follow{UserID: userID, MediaType: mt, MediaID: id})
}

func (s *service) Unfollow(ctx context.Context, userID binuuid.ID, mt string, id int64) error {
	if !IsValidMediaType(mt) {
		return ErrBadMediaType
	}
	// ⚠️ 幂等: 没追过也算成功 —— "取消追番"的期望结果是"它不在追番里"。
	_, err := s.repo.DeleteFollow(ctx, userID, mt, id)
	return err
}

// ListFollows mediaTypes 已由 API 层按白名单归一 (pkg/typefilter); 再收窄到可追的类型 (见 followableTypes),
// 在数据库里过滤 —— 分页与 total 只算可追的。一个可追的都不剩时直接回空页。
func (s *service) ListFollows(ctx context.Context, userID binuuid.ID, mediaTypes []string, pg ListPage) (*FollowList, error) {
	if pg.After != nil && !pg.After.valid() {
		return nil, ErrBadFollowPosition
	}
	types := followableOf(mediaTypes)
	if len(types) == 0 {
		return &FollowList{}, nil
	}
	off, lim := paging(pg.Page, pg.Size)
	rows, total, err := s.repo.ListFollows(ctx, userID, types, pg.After, off, lim)
	if err != nil {
		return nil, err
	}
	return &FollowList{Items: rows, Total: total, Last: lastFollow(rows)}, nil
}

func (s *service) CheckFollows(ctx context.Context, userID binuuid.ID, mt string, ids []int64) ([]int64, error) {
	if !IsValidMediaType(mt) {
		return nil, ErrBadMediaType
	}
	// 不可追的类型不可能有追番记录 (Follow 挡在写入前), ⛔ 不为一个必然的空集查库
	if !IsFollowable(mt) {
		return nil, nil
	}
	return s.repo.SelectFollowedIDs(ctx, userID, mt, ids)
}

// ListFollowUpdates 算"我追的番里出了新集的"。
//
// ⭐ "什么算更新"这条【业务规则】在这里, ⛔ 不在网关 —— 网关只做扇出与拼装。
// 规则: 站内最新集号 > 我看到的集号。没看过的按 0 算, 于是"追了还没开始看"
// 也会出现在更新里 —— 这是对的, 那正是最该被提醒的情况。
//
// ⚠️ 按类型分组批量查, ⛔ 不为每部作品各打一次 —— 一个人追几十部,
// 那就是几十次往返。
func (s *service) ListFollowUpdates(ctx context.Context, userID binuuid.ID, mediaTypes []string, limit int) (FollowUpdates, error) {
	all, err := s.repo.AllFollows(ctx, userID)
	if err != nil {
		return FollowUpdates{}, err
	}
	// ⭐ 领域过滤 (公开 / 私密): 追的番是几十量级, 全取后在内存里滤 —— 这里不分页, 不存在翻页不准的问题
	allow := map[string]bool{}
	for _, t := range mediaTypes {
		allow[t] = true
	}
	byType := map[string][]int64{}
	for _, f := range all {
		// 规则收紧前追的、现在不可追的类型不报更新 (见 followableTypes)
		if !IsFollowable(f.MediaType) || (len(allow) > 0 && !allow[f.MediaType]) {
			continue
		}
		byType[f.MediaType] = append(byType[f.MediaType], f.MediaID)
	}

	out := []FollowUpdate{}
	var (
		failed      error // 某一类没取成的原因 (有几类时是其中一个)
		failedTypes []string
	)
	for mt, ids := range byType {
		latest, err := s.episodes.LatestEpisodes(ctx, mt, ids)
		if err != nil {
			// ⚠️ 单类型失败 → 该类型没有更新可报, 其余照常 (⛔ 不让整个案头的"更新了"消失), 但要留痕。
			slog.WarnContext(ctx, "「更新了」取最新集数失败, 该类型不报更新", "media_type", mt, "count", len(ids), "err", err)
			failed = err
			failedTypes = append(failedTypes, mt)
			continue
		}
		seen := map[int64]int32{}
		unknown := false
		if s.watched != nil {
			w, err := s.watched.WatchedEpisodes(ctx, mt, ids)
			if err == nil {
				seen = w
			} else {
				// ⚠️ 查不到已看集数时仍列出 (跳过会让整段消失), 但明说 WatchedUnknown ——
				// 客户端只显示「更新到第 X 集」, ⛔ 不显示按 0 算出来的新集数。
				unknown = true
				slog.WarnContext(ctx, "「更新了」取已看集数失败, 这一类标为已看集数未知", "media_type", mt, "count", len(ids), "err", err)
			}
		}
		for _, id := range ids {
			m := latest[id]
			l, w := m.LatestEpisode, seen[id]
			if l > w {
				out = append(out, FollowUpdate{
					Media: MediaRef{MediaType: mt, MediaID: id}, Watched: w, Latest: l,
					NewCount: l - w, LatestAt: m.UpdatedAt, WatchedUnknown: unknown,
				})
			}
		}
	}
	// 一条更新都没有、而其中有类没取成: 不知道有没有, ⛔ 不答成「没有更新」
	if len(out) == 0 && failed != nil {
		return FollowUpdates{}, fmt.Errorf("取最新集数失败: %w", failed)
	}
	// ⚠️ 顺序固定: 已看集数已知的在前 (新集数多的在前), 未知的在后 (最新集号大的在前), 再按类型+id ——
	// ⛔ 未知的那批新集数是按 0 算的, 不能让它决定排序; map 迭代顺序随机, 不排的话每次刷新顺序都不同。
	sort.Slice(out, func(i, j int) bool {
		if out[i].WatchedUnknown != out[j].WatchedUnknown {
			return !out[i].WatchedUnknown
		}
		if out[i].WatchedUnknown && out[i].Latest != out[j].Latest {
			return out[i].Latest > out[j].Latest
		}
		if out[i].NewCount != out[j].NewCount {
			return out[i].NewCount > out[j].NewCount
		}
		if out[i].Media.MediaType != out[j].Media.MediaType {
			return out[i].Media.MediaType < out[j].Media.MediaType
		}
		return out[i].Media.MediaID < out[j].Media.MediaID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return FollowUpdates{Items: out, FailedTypes: failedTypes}, nil
}

// ---- 片单 ----

// autoSpecs 内置片单 —— 成员是【算出来的】, 不存 collection_items。
//
// ⚠️ 它们【不入库】: 每个用户都有, 建行只会让 collections 表凭空多出 N×用户数 行,
// 而且新用户注册时还要记得补。⇒ 列表时合成, ⛔ 不落地。
var autoSpecs = []struct {
	id   int64
	key  string
	name string
}{
	{AutoIDFollowing, AutoFollowing, "在追"},
	{AutoIDFavorites, AutoFavorites, "我的收藏"},
}

func (s *service) ListCollections(ctx context.Context, userID binuuid.ID, domain string, types []string, contains *MediaRef) (CollectionList, error) {
	if domain != "" && domain != DomainVideo && domain != DomainMusic {
		domain = "" // ⚠️ 不认识的 domain 当"不过滤", ⛔ 不报错 —— 客户端版本不同步时不该整页失败
	}
	if err := validateContains(contains, types); err != nil {
		return CollectionList{}, err
	}
	rows, err := s.repo.ListCollections(ctx, userID)
	if err != nil {
		return CollectionList{}, err
	}
	ids := make([]int64, 0, len(rows))
	for _, c := range rows {
		ids = append(ids, c.ID)
	}
	// ⭐ 计数与预览只算领域内的类型 (公开页上不出现私密封面, 数量也不把私密的算进去)
	counts, err := s.repo.CountItems(ctx, ids, types)
	if err != nil {
		return CollectionList{}, err
	}
	previews, err := s.repo.PreviewItems(ctx, ids, 3, types)
	if err != nil {
		return CollectionList{}, err
	}
	// 有成员但一个都不在领域内的手建片单 = 这个领域里的"别人的片单", 整条不出现 (⛔ 不显示成「0 部」)
	allCounts := counts
	if len(types) > 0 {
		if allCounts, err = s.repo.CountItems(ctx, ids, nil); err != nil {
			return CollectionList{}, err
		}
	}
	// ids 全部来自上面按 user_id 取出的片单 ⇒ 只在调用者自己的片单里查归属
	var containing map[int64]bool
	if contains != nil {
		if containing, err = s.repo.CollectionsContaining(ctx, ids, contains.MediaType, contains.MediaID); err != nil {
			return CollectionList{}, err
		}
	}

	out := []CollectionView{}
	var failedAutoKeys []string
	listed := domain == "" || domain == DomainVideo // 内置片单属于视频, 只看音乐歌单时不列
	// ⭐ 内置片单排最前 —— 它们是"我在追 / 我收藏的", 使用频率远高于手建的。
	for _, spec := range autoSpecs {
		v, err := s.autoView(ctx, userID, spec.id, spec.key, spec.name, types)
		if errors.Is(err, ErrNotFound) {
			continue // 这里没有这个内置片单 (收藏来源未装配)
		}
		if err != nil {
			// 算不出来就缺这一条 (告诉调用方是哪个), ⛔ 不让整页失败
			slog.WarnContext(ctx, "算内置片单失败, 列表里缺这一条", "auto_key", spec.key, "err", err)
			if listed {
				failedAutoKeys = append(failedAutoKeys, spec.key)
			}
			continue
		}
		if listed {
			out = append(out, *v)
		}
	}
	for _, c := range rows {
		if counts[c.ID] == 0 && allCounts[c.ID] > 0 {
			continue
		}
		pv := toRefs(previews[c.ID])
		if domain != "" && !matchesDomain(pv, domain) {
			continue
		}
		v := CollectionView{Collection: c, ItemCount: counts[c.ID], Preview: pv}
		if contains != nil && c.Kind != KindAuto {
			in := containing[c.ID]
			v.ContainsMedia = &in
		}
		out = append(out, v)
	}
	return CollectionList{Items: out, FailedAutoKeys: failedAutoKeys}, nil
}

// validateContains 查归属的作品: 类型在白名单、id 为正, 且类型落在这次的类型集合里 (集合非空时)。
func validateContains(m *MediaRef, types []string) error {
	if m == nil {
		return nil
	}
	if !IsValidMediaType(m.MediaType) {
		return ErrBadMediaType
	}
	if m.MediaID <= 0 {
		return ErrBadMediaID
	}
	if len(types) > 0 && !slices.Contains(types, m.MediaType) {
		return ErrMediaOutOfTypes
	}
	return nil
}

// autoView 合成一个内置片单 (不入库); 没有这个内置片单 → ErrNotFound。types 非空时只留这些类型的成员 (内容领域)。
func (s *service) autoView(ctx context.Context, userID binuuid.ID, id int64, key, name string, types []string) (*CollectionView, error) {
	var refs []MediaRef
	switch key {
	case AutoFollowing:
		rows, err := s.repo.AllFollows(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, f := range rows {
			// 只列可追的类型, 与「在追」列表同一条规则 (见 followableTypes)
			if IsFollowable(f.MediaType) {
				refs = append(refs, MediaRef{MediaType: f.MediaType, MediaID: f.MediaID})
			}
		}
	case AutoFavorites:
		if s.favs == nil {
			return nil, ErrNotFound
		}
		r, err := s.favs.ListFavorites(ctx, 200)
		if err != nil {
			return nil, err
		}
		refs = r
	default:
		return nil, ErrNotFound
	}
	// ⭐ 领域过滤在内存里做: 成员是算出来的 (追番几十 / 收藏取前 200), 不是表 —— 没有分页不准的问题
	if len(types) > 0 {
		allow := map[string]bool{}
		for _, t := range types {
			allow[t] = true
		}
		kept := refs[:0:0]
		for _, r := range refs {
			if allow[r.MediaType] {
				kept = append(kept, r)
			}
		}
		refs = kept
	}
	k := key
	preview := refs
	if len(preview) > 3 {
		preview = preview[:3]
	}
	return &CollectionView{
		Collection: &Collection{
			// ⭐ 固定负 id —— 见 model.go 的说明: 它让 id 保持唯一且可寻址,
			// 客户端因此不需要为内置片单写任何特判。
			ID: id, UserID: userID, Name: name, Kind: KindAuto, AutoKey: &k,
		},
		ItemCount: len(refs), Preview: preview, allRefs: refs,
	}, nil
}

func (s *service) CreateCollection(ctx context.Context, userID binuuid.ID, name string) (*CollectionView, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrEmptyName
	}
	if len([]rune(name)) > MaxNameLen {
		return nil, ErrNameTooLong
	}
	c := &Collection{UserID: userID, Name: name, Kind: KindManual}
	if err := s.repo.InsertCollection(ctx, c); err != nil {
		return nil, err
	}
	return &CollectionView{Collection: c, ItemCount: 0}, nil
}

func (s *service) GetCollection(ctx context.Context, userID binuuid.ID, id int64, types []string, pg ListPage) (*CollectionDetail, error) {
	// ⭐ 内置片单: 成员是算出来的, 不在 collection_items 里。
	// ⚠️ 这【不是】"看输入选路"的分发 —— id 是【标识符】, 负号只是标明这一条
	// 不落在自增主键空间里。同一个操作 (取某个片单及其成员), 两种存储来源。
	if key := AutoKeyByID(id); key != "" {
		return s.getAuto(ctx, userID, id, key, types, pg)
	}
	if pg.After != nil && !pg.After.valid() {
		return nil, ErrBadItemPosition
	}
	c, err := s.findCollection(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	off, lim := paging(pg.Page, pg.Size)
	items, total, err := s.repo.ListItems(ctx, id, types, pg.After, off, lim)
	if err != nil {
		return nil, err
	}
	// ⭐ 数量与成员同一口径 (领域内), ⛔ 不出现「3 部」却只列出 1 部
	return &CollectionDetail{
		View: &CollectionView{Collection: c, ItemCount: int(total)}, Items: toRefs(items), Total: total, Last: lastItem(items),
	}, nil
}

func (s *service) UpdateCollection(ctx context.Context, userID binuuid.ID, id int64, name string) (*CollectionView, error) {
	c, err := s.ownedManual(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	fields := map[string]any{}
	if name = strings.TrimSpace(name); name != "" {
		if len([]rune(name)) > MaxNameLen {
			return nil, ErrNameTooLong
		}
		fields["name"] = name
	}
	if len(fields) == 0 {
		return &CollectionView{Collection: c}, nil
	}
	// 部数在改名【之前】取: 取不到时什么都还没改, 直接报错; ⛔ 不在改完之后把取不到说成 0 部
	counts, err := s.repo.CountItems(ctx, []int64{id}, nil)
	if err != nil {
		return nil, err
	}
	n, err := s.repo.UpdateCollection(ctx, userID, id, fields)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	renamed, err := s.findCollection(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return &CollectionView{Collection: renamed, ItemCount: counts[id]}, nil
}

func (s *service) DeleteCollection(ctx context.Context, userID binuuid.ID, id int64) error {
	if _, err := s.ownedManual(ctx, userID, id); err != nil {
		return err
	}
	n, err := s.repo.DeleteCollection(ctx, userID, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *service) AddItem(ctx context.Context, userID binuuid.ID, id int64, mt string, mediaID int64) error {
	if !IsValidMediaType(mt) {
		return ErrBadMediaType
	}
	if mediaID <= 0 {
		return ErrBadMediaID
	}
	if _, err := s.ownedManual(ctx, userID, id); err != nil {
		return err
	}
	return s.repo.InsertItem(ctx, &CollectionItem{CollectionID: id, MediaType: mt, MediaID: mediaID})
}

func (s *service) RemoveItem(ctx context.Context, userID binuuid.ID, id int64, mt string, mediaID int64) error {
	if !IsValidMediaType(mt) {
		return ErrBadMediaType
	}
	if _, err := s.ownedManual(ctx, userID, id); err != nil {
		return err
	}
	// ⚠️ 幂等: 本来就不在里面也算成功。
	_, err := s.repo.DeleteItem(ctx, id, mt, mediaID)
	return err
}

// ownedManual 断言这个片单属于调用者【且】是手建的。
//
// ⛔ 两个断言必须在同一处 —— 分开写的话下一个人只调其中一个就是一个越权入口。
func (s *service) ownedManual(ctx context.Context, userID binuuid.ID, id int64) (*Collection, error) {
	// ⛔ 内置片单在查库【之前】挡住, 否则负 id 查不到会退化成
	// "片单不存在", 而那个错误信息说不清真正的原因。
	if AutoKeyByID(id) != "" {
		return nil, ErrAutoImmutable
	}
	c, err := s.findCollection(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if c.Kind == KindAuto {
		return nil, ErrAutoImmutable
	}
	return c, nil
}

// getAuto 取内置片单及其 (算出来的) 成员。
//
// ⚠️ 分页在内存里做 —— 成员是算出来的, 没有可分页的表。
// ⛔ 不要因此把上限去掉: autoView 里取收藏时已经封了 200 条。
func (s *service) getAuto(ctx context.Context, userID binuuid.ID, id int64, key string, types []string, pg ListPage) (*CollectionDetail, error) {
	name := key
	for _, spec := range autoSpecs {
		if spec.key == key {
			name = spec.name
		}
	}
	v, err := s.autoView(ctx, userID, id, key, name, types)
	if err != nil {
		return nil, err
	}
	refs := v.allRefs
	total := int64(len(refs))
	off, lim := paging(pg.Page, pg.Size)
	if off >= len(refs) {
		return &CollectionDetail{View: v, Items: []MediaRef{}, Total: total}, nil
	}
	end := off + lim
	if end > len(refs) {
		end = len(refs)
	}
	return &CollectionDetail{View: v, Items: refs[off:end], Total: total}, nil
}

// ---- helper ----

// findCollection 取这个用户的一个片单; 没有 (或不是他的) → ErrNotFound, 没查成原样返回。
// ⛔ 本层取片单只走这里, 不直接调 repo.GetCollection: 漏掉这层翻译, 「没有」对外就成了 500。
func (s *service) findCollection(ctx context.Context, userID binuuid.ID, id int64) (*Collection, error) {
	c, err := s.repo.GetCollection(ctx, userID, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

func toRefs(items []*CollectionItem) []MediaRef {
	out := make([]MediaRef, 0, len(items))
	for _, it := range items {
		out = append(out, MediaRef{MediaType: it.MediaType, MediaID: it.MediaID})
	}
	return out
}

// matchesDomain 片单归哪个域, 由它【第一个成员】决定。
//
// ⚠️ 空片单归 video —— 它还没有成员, 而片库 tab 是主场;
// ⛔ 不要让空片单两个 tab 都不出现, 那样用户新建完就找不到它了。
func matchesDomain(refs []MediaRef, domain string) bool {
	if len(refs) == 0 {
		return domain == DomainVideo
	}
	return DomainOf(refs[0].MediaType) == domain
}

func paging(page, size int) (offset, limit int) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return (page - 1) * size, size
}
