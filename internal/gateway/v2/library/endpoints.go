package library

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// errPartNotComputed library 说有一块没算出来 (具体原因在它的日志里)。
var errPartNotComputed = connect.NewError(connect.CodeUnavailable, errors.New("片库的一部分暂时没取到, 请稍后重试"))

// checkMax 批量查追番态一次最多几个 —— 与收藏那边同一个上限。
const checkMax = 100

// ---- 追番 ----

// ListUpdates GET /api/v2/me/updates —— 案头的"更新了"。
//
// ⇒ library.ListFollowUpdates ⟶ 网关补卡片。
// ⛔ "什么算更新"的规则不在这里, 在 library 服务里。
func (h *Handler) ListUpdates(ctx context.Context, req api.ListUpdatesRequestObject) (api.ListUpdatesResponseObject, error) {
	// 契约: 默认 20, 最大 50
	limit := shared.ClampLimit(req.Params.Limit, 20, 50)
	// ⭐ 领域 (缺省公开): 公开的首页 / 在追角标不出现私密作品
	f, err := shared.ResolveMeDomain(ctx, req.Params.Domain, nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.lib.ListFollowUpdates(ctx, client.NewMediaRequest(ctx,
		&libraryv1.ListFollowUpdatesRequest{Limit: limit, MediaTypes: f.Set}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetItems()
	refs := make([]*libraryv1.MediaRef, 0, len(raw))
	for _, u := range raw {
		refs = append(refs, u.GetMedia())
	}
	// ⭐ 按【类型 + 编号】配卡 —— 编号只在同类型内唯一 (见 cardIndex)
	var fails shared.Failures
	cards := h.indexCards(ctx, refs, &fails)
	for _, mt := range resp.Msg.GetFailedMediaTypes() {
		fails.AddType(ctx, "library.updates", shared.ContractMediaType(mt), errPartNotComputed)
	}

	items := make([]api.UpdateItem, 0, len(raw))
	for _, u := range raw {
		c, ok := cards.find(u.GetMedia())
		if !ok {
			// ⚠️ 补不出卡片就跳过这一条 —— 一个没有标题与封面的"更新"
			// 在案头上是一块空白, ⛔ 比少一条更糟。
			continue
		}
		it := api.UpdateItem{
			Card:           c,
			WatchedEpisode: int(u.GetWatchedEpisode()),
			LatestEpisode:  int(u.GetLatestEpisode()),
			NewEpisodes:    int(u.GetNewEpisodes()),
		}
		if u.GetWatchedUnknown() {
			v := true
			it.WatchedUnknown = &v
		}
		// ⚠️ 里番没有 updated_at ⇒ 该类型上本字段缺失, ⛔ 不发零值时间
		// (客户端会把它渲染成 1970 年)。
		if ts := u.GetLatestAt(); ts != nil && ts.IsValid() {
			t := ts.AsTime()
			it.LatestAt = &t
		}
		items = append(items, it)
	}
	// 有更新却一张卡都补不出: 是取失败就返回那次失败, ⛔ 不答成「没有更新」
	if err := fails.ErrIfEmpty(len(items)); err != nil {
		return nil, err
	}
	return api.ListUpdates200JSONResponse{Items: items, Missing: fails.Missing()}, nil
}

// FollowMedia PUT /api/v2/me/follows/{mediaType}/{id}。
func (h *Handler) FollowMedia(ctx context.Context, req api.FollowMediaRequestObject) (api.FollowMediaResponseObject, error) {
	if err := shared.RequireAdult(ctx, req.MediaType); err != nil {
		return nil, err
	}
	mt, err := downType(req.MediaType)
	if err != nil {
		return nil, err
	}
	if _, err := h.lib.Follow(ctx, client.NewMediaRequest(ctx, &libraryv1.FollowRequest{
		Media: &libraryv1.MediaRef{MediaType: mt, MediaId: req.Id},
	})); err != nil {
		return nil, err
	}
	return api.FollowMedia204Response{}, nil
}

// UnfollowMedia DELETE /api/v2/me/follows/{mediaType}/{id}。
func (h *Handler) UnfollowMedia(ctx context.Context, req api.UnfollowMediaRequestObject) (api.UnfollowMediaResponseObject, error) {
	mt, err := downType(req.MediaType)
	if err != nil {
		return nil, err
	}
	if _, err := h.lib.Unfollow(ctx, client.NewMediaRequest(ctx, &libraryv1.UnfollowRequest{
		Media: &libraryv1.MediaRef{MediaType: mt, MediaId: req.Id},
	})); err != nil {
		return nil, err
	}
	return api.UnfollowMedia204Response{}, nil
}

// CheckFollows GET /api/v2/me/follows/status。
func (h *Handler) CheckFollows(ctx context.Context, req api.CheckFollowsRequestObject) (api.CheckFollowsResponseObject, error) {
	mt, err := downType(req.Params.MediaType)
	if err != nil {
		return nil, err
	}
	ids := parseIDs(req.Params.Ids)
	if len(ids) == 0 {
		return api.CheckFollows200JSONResponse{FollowedIds: []int64{}}, nil
	}
	resp, err := h.lib.CheckFollows(ctx, client.NewMediaRequest(ctx,
		&libraryv1.CheckFollowsRequest{MediaType: mt, MediaIds: ids}))
	if err != nil {
		return nil, err
	}
	got := resp.Msg.GetFollowedIds()
	if got == nil {
		got = []int64{}
	}
	return api.CheckFollows200JSONResponse{FollowedIds: got}, nil
}

// ---- 片单 ----

// ListCollections GET /api/v2/me/collections。
func (h *Handler) ListCollections(ctx context.Context, req api.ListCollectionsRequestObject) (api.ListCollectionsResponseObject, error) {
	domain := ""
	if req.Params.Domain != nil {
		domain = string(*req.Params.Domain)
	}
	// ⚠️ 这里没有内容领域参数 —— 本端点的 domain 已被 video / music 占用; 将来要私密片单再另起名字。
	types := shared.CollectionTypes()
	contains, err := containsMediaParam(req.Params.MediaType, req.Params.MediaId, types)
	if err != nil {
		return nil, err
	}
	resp, err := h.lib.ListCollections(ctx, client.NewMediaRequest(ctx,
		&libraryv1.ListCollectionsRequest{Domain: domain, MediaTypes: types, ContainsMedia: contains}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetItems()
	items := make([]api.Collection, 0, len(raw))
	for _, c := range raw {
		items = append(items, h.collectionOf(ctx, c))
	}
	var fails shared.Failures
	if n := len(resp.Msg.GetFailedAutoKeys()); n > 0 {
		fails.AddCollections(ctx, "library.collections", n, errPartNotComputed)
	}
	if err := fails.ErrIfEmpty(len(items)); err != nil {
		return nil, err
	}
	return api.ListCollections200JSONResponse{Items: items, Missing: fails.Missing()}, nil
}

// CreateCollection POST /api/v2/me/collections。
func (h *Handler) CreateCollection(ctx context.Context, req api.CreateCollectionRequestObject) (api.CreateCollectionResponseObject, error) {
	if req.Body == nil {
		return nil, shared.BadRequest("缺少请求体")
	}
	resp, err := h.lib.CreateCollection(ctx, client.NewMediaRequest(ctx,
		&libraryv1.CreateCollectionRequest{Name: req.Body.Name}))
	if err != nil {
		return nil, err
	}
	return api.CreateCollection201JSONResponse(h.collectionOf(ctx, resp.Msg.GetCollection())), nil
}

// GetCollection GET /api/v2/me/collections/{id}。
//
// 手建片单按「上一页最后一部」翻页: 作品就在这一页上移出, 按 offset 取下一页会漏掉同样多的几部。
// 内置片单的成员是算出来的, 没有位置, 照旧按 offset (下游不给 last, 游标里也就没有)。
func (h *Handler) GetCollection(ctx context.Context, req api.GetCollectionRequestObject) (api.GetCollectionResponseObject, error) {
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	types := shared.CollectionTypes()
	resp, err := h.lib.GetCollection(ctx, client.NewMediaRequest(ctx,
		&libraryv1.GetCollectionRequest{
			Id: req.Id, Page: page, PageSize: size, MediaTypes: types,
			After: itemPositionRequest(shared.DecodePositionCursor(req.Params.Cursor)),
		}))
	if err != nil {
		return nil, err
	}
	cards, missing, err := h.cardsByRef(ctx, resp.Msg.GetItems())
	if err != nil {
		return nil, err
	}
	out := api.CollectionDetail{
		Collection: h.collectionOf(ctx, resp.Msg.GetCollection()),
		Items:      cards,
		Missing:    missing,
	}
	out.NextCursor = shared.OptStr(shared.NextPositionCursor(req.Params.Limit, req.Params.Cursor, len(resp.Msg.GetItems()), itemPositionOf(resp.Msg.GetLast())))
	return api.GetCollection200JSONResponse(out), nil
}

// itemPositionRequest 游标里的位置 → 下游的 after; 没有位置为 nil (下游按 page 取)。
func itemPositionRequest(p *shared.ListPosition) *libraryv1.CollectionItemPosition {
	if p == nil {
		return nil
	}
	return &libraryv1.CollectionItemPosition{
		AddedAt: timestamppb.New(p.SortedAt), Media: &libraryv1.MediaRef{MediaType: p.MediaType, MediaId: p.MediaID},
	}
}

// itemPositionOf 下游给的这一页最后一部 → 游标里的位置; 没给为 nil。
func itemPositionOf(p *libraryv1.CollectionItemPosition) *shared.ListPosition {
	if p == nil {
		return nil
	}
	return &shared.ListPosition{SortedAt: p.GetAddedAt().AsTime(), MediaType: p.GetMedia().GetMediaType(), MediaID: p.GetMedia().GetMediaId()}
}

// followPositionRequest 同 itemPositionRequest, 在追列表用。
func followPositionRequest(p *shared.ListPosition) *libraryv1.FollowPosition {
	if p == nil {
		return nil
	}
	return &libraryv1.FollowPosition{
		Since: timestamppb.New(p.SortedAt), Media: &libraryv1.MediaRef{MediaType: p.MediaType, MediaId: p.MediaID},
	}
}

// followPositionOf 同 itemPositionOf, 在追列表用。
func followPositionOf(p *libraryv1.FollowPosition) *shared.ListPosition {
	if p == nil {
		return nil
	}
	return &shared.ListPosition{SortedAt: p.GetSince().AsTime(), MediaType: p.GetMedia().GetMediaType(), MediaID: p.GetMedia().GetMediaId()}
}

// UpdateCollection PATCH /api/v2/me/collections/{id}。
func (h *Handler) UpdateCollection(ctx context.Context, req api.UpdateCollectionRequestObject) (api.UpdateCollectionResponseObject, error) {
	if req.Body == nil {
		return nil, shared.BadRequest("缺少请求体")
	}
	in := &libraryv1.UpdateCollectionRequest{Id: req.Id}
	if req.Body.Name != nil {
		in.Name = *req.Body.Name
	}
	resp, err := h.lib.UpdateCollection(ctx, client.NewMediaRequest(ctx, in))
	if err != nil {
		return nil, err
	}
	return api.UpdateCollection200JSONResponse(h.collectionOf(ctx, resp.Msg.GetCollection())), nil
}

// DeleteCollection DELETE /api/v2/me/collections/{id}。
func (h *Handler) DeleteCollection(ctx context.Context, req api.DeleteCollectionRequestObject) (api.DeleteCollectionResponseObject, error) {
	if _, err := h.lib.DeleteCollection(ctx, client.NewMediaRequest(ctx,
		&libraryv1.DeleteCollectionRequest{Id: req.Id})); err != nil {
		return nil, err
	}
	return api.DeleteCollection204Response{}, nil
}

// AddCollectionItem PUT /api/v2/me/collections/{id}/items/{mediaType}/{mediaId}。
func (h *Handler) AddCollectionItem(ctx context.Context, req api.AddCollectionItemRequestObject) (api.AddCollectionItemResponseObject, error) {
	if err := shared.RequireAdult(ctx, req.MediaType); err != nil {
		return nil, err
	}
	mt, err := downType(req.MediaType)
	if err != nil {
		return nil, err
	}
	if _, err := h.lib.AddItem(ctx, client.NewMediaRequest(ctx, &libraryv1.AddItemRequest{
		CollectionId: req.Id, Media: &libraryv1.MediaRef{MediaType: mt, MediaId: req.MediaId},
	})); err != nil {
		return nil, err
	}
	return api.AddCollectionItem204Response{}, nil
}

// RemoveCollectionItem DELETE /api/v2/me/collections/{id}/items/{mediaType}/{mediaId}。
func (h *Handler) RemoveCollectionItem(ctx context.Context, req api.RemoveCollectionItemRequestObject) (api.RemoveCollectionItemResponseObject, error) {
	mt, err := downType(req.MediaType)
	if err != nil {
		return nil, err
	}
	if _, err := h.lib.RemoveItem(ctx, client.NewMediaRequest(ctx, &libraryv1.RemoveItemRequest{
		CollectionId: req.Id, Media: &libraryv1.MediaRef{MediaType: mt, MediaId: req.MediaId},
	})); err != nil {
		return nil, err
	}
	return api.RemoveCollectionItem204Response{}, nil
}

// containsMediaParam 片单归属查询的作品 (mediaType + mediaId 一起给; 都不给 = 不查)。
// 类型必须在片单算的类型里: 私密作品不进片单的列表, 也就没有归属可查 ⇒ 400, ⛔ 不静默回 false。
func containsMediaParam(mt *api.MediaType, id *int64, types []string) (*libraryv1.MediaRef, error) {
	if mt == nil && id == nil {
		return nil, nil
	}
	if mt == nil || id == nil {
		return nil, shared.BadRequest("mediaType 与 mediaId 要一起给")
	}
	d, err := downType(*mt)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(types, d) {
		return nil, shared.BadRequest("片单只展示公开作品, " + string(*mt) + " 不能查片单归属")
	}
	return &libraryv1.MediaRef{MediaType: d, MediaId: *id}, nil
}

// ---- 映射 ----

// collectionOf 把下游片单换成契约形状, 并把 preview 坐标补成卡片。
func (h *Handler) collectionOf(ctx context.Context, c *libraryv1.Collection) api.Collection {
	if c == nil {
		return api.Collection{}
	}
	kind := api.CollectionKindManual
	if c.GetKind() == libraryv1.CollectionKind_COLLECTION_KIND_AUTO {
		kind = api.CollectionKindAuto
	}
	out := api.Collection{
		Id: c.GetId(), Name: c.GetName(), Kind: kind, ItemCount: int(c.GetItemCount()),
	}
	if k := c.GetAutoKey(); k != "" {
		v := api.CollectionAutoKey(k)
		out.AutoKey = &v
	}
	if pv := c.GetPreview(); len(pv) > 0 {
		// 封面堆只是点缀: 取不到就没有封面 (已留痕), 片单的名字与部数照出
		cards, _, err := h.cardsByRef(ctx, pv)
		if err != nil {
			cards = []api.MediaCard{}
		}
		out.PreviewCards = &cards
	}
	if ts := c.GetUpdatedAt(); ts != nil {
		t := ts.AsTime()
		out.UpdatedAt = &t
	}
	out.ContainsMedia = c.ContainsMedia
	return out
}

// downType 翻译成下游写法, 翻不出来 400。
//
// ⛔ 翻不出来时不能传空串: 空串在 library 的 List 里语义是"全部类型"。
func downType(mt api.MediaType) (string, error) {
	d := shared.DownstreamMediaType(mt)
	if d == "" {
		return "", shared.BadRequest("不支持的 mediaType: " + string(mt))
	}
	return d, nil
}

// parseIDs 解析逗号分隔的 id 串; 脏值跳过, 超限截断。
func parseIDs(raw string) []int64 {
	parts := strings.Split(raw, ",")
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		out = append(out, id)
		if len(out) == checkMax {
			break
		}
	}
	return out
}

// ListFollows GET /api/v2/me/follows —— 追番列表。
//
// ⇒ library.ListFollows ⟶ 网关补卡片。
// ⚠️ 与 /me/favorites 是【两件事】: 追番在 follows 表, 收藏在 favorites 表。
// ⛔ 2026-09-08 之前追番是收藏的别名, 现在不是了。
// ⭐ 按「上一页最后一部」翻页, 理由同片单: 翻页途中不追了几部, 按 offset 取下一页会漏掉同样多的几部。
func (h *Handler) ListFollows(ctx context.Context, req api.ListFollowsRequestObject) (api.ListFollowsResponseObject, error) {
	// ⭐ 领域 (公开 / 私密, 缺省公开) 由下游在数据库里过滤, 见 shared.ResolveMeDomain
	f, err := shared.ResolveMeDomain(ctx, req.Params.Domain, req.Params.MediaType)
	if err != nil {
		return nil, err
	}
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	resp, err := h.lib.ListFollows(ctx, client.NewMediaRequest(ctx, &libraryv1.ListFollowsRequest{
		MediaType: f.Single, MediaTypes: f.Set, Page: page, PageSize: size,
		After: followPositionRequest(shared.DecodePositionCursor(req.Params.Cursor)),
	}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetItems()
	refs := make([]*libraryv1.MediaRef, 0, len(raw))
	for _, f := range raw {
		refs = append(refs, f.GetMedia())
	}
	cards, missing, err := h.cardsByRef(ctx, refs)
	if err != nil {
		return nil, err
	}
	// total: 下游按同一组类型过滤数出的总数 (「我的私密」在追页头部的数, ⛔ 不让客户端累加各页)
	total := int(resp.Msg.GetTotal())
	return api.ListFollows200JSONResponse(api.MediaCardPage{
		Items:      cards,
		NextCursor: shared.OptStr(shared.NextPositionCursor(req.Params.Limit, req.Params.Cursor, len(raw), followPositionOf(resp.Msg.GetLast()))),
		Total:      &total,
		Missing:    missing,
	}), nil
}
