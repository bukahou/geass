package library

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"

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
	ErrNotFollowable = errors.New("这个类型没有分集, 不能追")
	ErrEmptyName     = errors.New("片单名不能为空")
	ErrNameTooLong   = fmt.Errorf("片单名超过 %d 字", MaxNameLen)
)

// EpisodeSource 供 library 查"站内最新第几集"。由 media 客户端实现。
//
// ⚠️ 在这里【重新声明】而不是 import media 的包: 依赖方向单向,
// 而且这样单测给个假实现就够。
type EpisodeSource interface {
	// LatestEpisodes 批量取每部作品站内最新集数。查不到的 key 缺失, ⛔ 不报错。
	LatestEpisodes(ctx context.Context, mediaType string, ids []int64) (map[int64]int32, error)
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
}

// FollowUpdate 一部"出了新集"的作品。
type FollowUpdate struct {
	Media    MediaRef
	Watched  int32
	Latest   int32
	NewCount int32
}

// Service 是 library 的业务层。
type Service interface {
	Follow(ctx context.Context, userID binuuid.ID, mt string, id int64) error
	Unfollow(ctx context.Context, userID binuuid.ID, mt string, id int64) error
	ListFollows(ctx context.Context, userID binuuid.ID, mt string, page, size int) ([]*Follow, int64, error)
	CheckFollows(ctx context.Context, userID binuuid.ID, mt string, ids []int64) ([]int64, error)
	ListFollowUpdates(ctx context.Context, userID binuuid.ID, limit int) ([]FollowUpdate, error)

	ListCollections(ctx context.Context, userID binuuid.ID, domain string) ([]CollectionView, error)
	CreateCollection(ctx context.Context, userID binuuid.ID, name string) (*CollectionView, error)
	GetCollection(ctx context.Context, userID binuuid.ID, id int64, page, size int) (*CollectionView, []MediaRef, int64, error)
	UpdateCollection(ctx context.Context, userID binuuid.ID, id int64, name string, setShare, share bool) (*CollectionView, error)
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

func (s *service) ListFollows(ctx context.Context, userID binuuid.ID, mt string, page, size int) ([]*Follow, int64, error) {
	if mt != "" && !IsValidMediaType(mt) {
		return nil, 0, ErrBadMediaType
	}
	off, lim := paging(page, size)
	return s.repo.ListFollows(ctx, userID, mt, off, lim)
}

func (s *service) CheckFollows(ctx context.Context, userID binuuid.ID, mt string, ids []int64) ([]int64, error) {
	if !IsValidMediaType(mt) {
		return nil, ErrBadMediaType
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
func (s *service) ListFollowUpdates(ctx context.Context, userID binuuid.ID, limit int) ([]FollowUpdate, error) {
	all, err := s.repo.AllFollows(ctx, userID)
	if err != nil {
		return nil, err
	}
	byType := map[string][]int64{}
	for _, f := range all {
		byType[f.MediaType] = append(byType[f.MediaType], f.MediaID)
	}

	out := []FollowUpdate{}
	for mt, ids := range byType {
		latest, err := s.episodes.LatestEpisodes(ctx, mt, ids)
		if err != nil {
			// ⚠️ 单类型失败 → 该类型没有更新可报, 其余照常。
			// ⛔ 不让整个案头的"更新了"消失。
			continue
		}
		seen := map[int64]int32{}
		if s.watched != nil {
			if w, err := s.watched.WatchedEpisodes(ctx, mt, ids); err == nil {
				seen = w
			}
			// ⚠️ 查不到已看集数时【当作 0】而不是跳过 —— 那样至少还能提醒"有内容",
			// ⛔ 跳过会让整段消失, 而用户完全看不出发生了什么。
		}
		for _, id := range ids {
			l := latest[id]
			w := seen[id]
			if l > w {
				out = append(out, FollowUpdate{
					Media: MediaRef{MediaType: mt, MediaID: id}, Watched: w, Latest: l, NewCount: l - w,
				})
			}
		}
	}
	// ⚠️ 顺序固定: 新集数多的在前, 同数按类型+id —— ⛔ map 迭代顺序随机,
	// 不排的话同一份数据每次刷新顺序都不同。
	sort.Slice(out, func(i, j int) bool {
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
	return out, nil
}

// ---- 片单 ----

// autoSpecs 内置片单 —— 成员是【算出来的】, 不存 collection_items。
//
// ⚠️ 它们【不入库】: 每个用户都有, 建行只会让 collections 表凭空多出 N×用户数 行,
// 而且新用户注册时还要记得补。⇒ 列表时合成, ⛔ 不落地。
var autoSpecs = []struct {
	key  string
	name string
}{
	{AutoFollowing, "在追"},
	{AutoFavorites, "我的收藏"},
}

func (s *service) ListCollections(ctx context.Context, userID binuuid.ID, domain string) ([]CollectionView, error) {
	if domain != "" && domain != DomainVideo && domain != DomainMusic {
		domain = "" // ⚠️ 不认识的 domain 当"不过滤", ⛔ 不报错 —— 客户端版本不同步时不该整页失败
	}
	rows, err := s.repo.ListCollections(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, c := range rows {
		ids = append(ids, c.ID)
	}
	counts, err := s.repo.CountItems(ctx, ids)
	if err != nil {
		return nil, err
	}
	previews, err := s.repo.PreviewItems(ctx, ids, 3)
	if err != nil {
		return nil, err
	}

	out := []CollectionView{}
	// ⭐ 内置片单排最前 —— 它们是"我在追 / 我收藏的", 使用频率远高于手建的。
	for _, spec := range autoSpecs {
		v, err := s.autoView(ctx, userID, spec.key, spec.name)
		if err != nil || v == nil {
			continue // 算不出来就不显示这一条, ⛔ 不让整页失败
		}
		if domain == "" || domain == DomainVideo {
			out = append(out, *v)
		}
	}
	for _, c := range rows {
		pv := toRefs(previews[c.ID])
		if domain != "" && !matchesDomain(pv, domain) {
			continue
		}
		out = append(out, CollectionView{Collection: c, ItemCount: counts[c.ID], Preview: pv})
	}
	return out, nil
}

// autoView 合成一个内置片单 (不入库)。
func (s *service) autoView(ctx context.Context, userID binuuid.ID, key, name string) (*CollectionView, error) {
	var refs []MediaRef
	switch key {
	case AutoFollowing:
		rows, err := s.repo.AllFollows(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, f := range rows {
			refs = append(refs, MediaRef{MediaType: f.MediaType, MediaID: f.MediaID})
		}
	case AutoFavorites:
		if s.favs == nil {
			return nil, nil
		}
		r, err := s.favs.ListFavorites(ctx, 200)
		if err != nil {
			return nil, err
		}
		refs = r
	default:
		return nil, nil
	}
	k := key
	preview := refs
	if len(preview) > 3 {
		preview = preview[:3]
	}
	return &CollectionView{
		Collection: &Collection{
			// ⚠️ id 为 0 —— auto 片单没有数据库行。客户端按 autoKey 而不是 id 定位它。
			// ⛔ 不要给它编一个假 id, 那会让"按 id 打开片单"在 auto 上静默走错。
			UserID: userID, Name: name, Kind: KindAuto, AutoKey: &k,
		},
		ItemCount: len(refs), Preview: preview,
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

func (s *service) GetCollection(ctx context.Context, userID binuuid.ID, id int64, page, size int) (*CollectionView, []MediaRef, int64, error) {
	c, err := s.repo.GetCollection(ctx, userID, id)
	if err != nil {
		return nil, nil, 0, err
	}
	if c == nil {
		return nil, nil, 0, ErrNotFound
	}
	off, lim := paging(page, size)
	items, total, err := s.repo.ListItems(ctx, id, off, lim)
	if err != nil {
		return nil, nil, 0, err
	}
	counts, _ := s.repo.CountItems(ctx, []int64{id})
	return &CollectionView{Collection: c, ItemCount: counts[id]}, toRefs(items), total, nil
}

func (s *service) UpdateCollection(ctx context.Context, userID binuuid.ID, id int64, name string, setShare, share bool) (*CollectionView, error) {
	c, err := s.repo.GetCollection(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, ErrNotFound
	}
	if c.Kind == KindAuto {
		return nil, ErrAutoImmutable
	}
	fields := map[string]any{}
	if name = strings.TrimSpace(name); name != "" {
		if len([]rune(name)) > MaxNameLen {
			return nil, ErrNameTooLong
		}
		fields["name"] = name
	}
	if setShare {
		fields["is_shareable"] = share
		if share {
			// ⚠️ 每次开启都换一个新 token —— 关掉再开等于"作废旧链接",
			// ⛔ 复用旧 token 会让用户以为收回了分享其实没有。
			tok, err := newShareToken()
			if err != nil {
				return nil, err
			}
			fields["share_token"] = tok
		} else {
			fields["share_token"] = nil
		}
	}
	if len(fields) == 0 {
		return &CollectionView{Collection: c}, nil
	}
	n, err := s.repo.UpdateCollection(ctx, userID, id, fields)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	c2, err := s.repo.GetCollection(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	counts, _ := s.repo.CountItems(ctx, []int64{id})
	return &CollectionView{Collection: c2, ItemCount: counts[id]}, nil
}

func (s *service) DeleteCollection(ctx context.Context, userID binuuid.ID, id int64) error {
	c, err := s.repo.GetCollection(ctx, userID, id)
	if err != nil {
		return err
	}
	if c == nil {
		return ErrNotFound
	}
	if c.Kind == KindAuto {
		return ErrAutoImmutable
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
	c, err := s.ownedManual(ctx, userID, id)
	if err != nil {
		return err
	}
	_ = c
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
	c, err := s.repo.GetCollection(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, ErrNotFound
	}
	if c.Kind == KindAuto {
		return nil, ErrAutoImmutable
	}
	return c, nil
}

// ---- helper ----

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

// newShareToken 生成不可猜的分享串。
//
// ⚠️ 用 crypto/rand, ⛔ 不用 math/rand —— 后者可预测, 而这个 token
// 就是分享链接的【全部】凭证。
func newShareToken() (string, error) {
	b := make([]byte, 18) // 24 个 base64url 字符
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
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
