package library

import (
	"context"
	"errors"
	"fmt"
	"github.com/bukahou/geass/pkg/typefilter"
	"log/slog"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	"github.com/bukahou/geass/pkg/binuuid"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名。
const MetadataKeyUserID = "x-user-id"

// API 是 LibraryService 的 gRPC handler 层。
type API struct{ svc Service }

// NewLibraryAPI 构造 handler 层。
func NewLibraryAPI(svc Service) *API { return &API{svc: svc} }

var _ libraryv1connect.LibraryServiceHandler = (*API)(nil)

// ---- 追番 ----

func (a *API) Follow(ctx context.Context, req *connect.Request[libraryv1.FollowRequest]) (*connect.Response[libraryv1.FollowResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	m := req.Msg.GetMedia()
	if err := a.svc.Follow(ctx, uid, m.GetMediaType(), m.GetMediaId()); err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&libraryv1.FollowResponse{}), nil
}

func (a *API) Unfollow(ctx context.Context, req *connect.Request[libraryv1.UnfollowRequest]) (*connect.Response[libraryv1.UnfollowResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	m := req.Msg.GetMedia()
	if err := a.svc.Unfollow(ctx, uid, m.GetMediaType(), m.GetMediaId()); err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&libraryv1.UnfollowResponse{}), nil
}

func (a *API) ListFollows(ctx context.Context, req *connect.Request[libraryv1.ListFollowsRequest]) (*connect.Response[libraryv1.ListFollowsResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	// ⭐ 单个类型或类型集合 (网关按领域传), 归一规则见 pkg/typefilter
	filter, err := typefilter.Resolve(req.Msg.GetMediaType(), req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, mapErr(ErrBadMediaType)
	}
	if filter.Empty {
		return connect.NewResponse(&libraryv1.ListFollowsResponse{Items: []*libraryv1.Follow{}}), nil
	}
	rows, total, err := a.svc.ListFollows(ctx, uid, filter.Types,
		int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, mapErr(err)
	}
	items := make([]*libraryv1.Follow, 0, len(rows))
	for _, f := range rows {
		items = append(items, &libraryv1.Follow{
			Media: &libraryv1.MediaRef{MediaType: f.MediaType, MediaId: f.MediaID},
			Since: timestamppb.New(f.Since),
		})
	}
	return connect.NewResponse(&libraryv1.ListFollowsResponse{Items: items, Total: total}), nil
}

func (a *API) CheckFollows(ctx context.Context, req *connect.Request[libraryv1.CheckFollowsRequest]) (*connect.Response[libraryv1.CheckFollowsResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	ids, err := a.svc.CheckFollows(ctx, uid, req.Msg.GetMediaType(), req.Msg.GetMediaIds())
	if err != nil {
		return nil, mapErr(err)
	}
	if ids == nil {
		ids = []int64{}
	}
	return connect.NewResponse(&libraryv1.CheckFollowsResponse{FollowedIds: ids, Followable: IsFollowable(req.Msg.GetMediaType())}), nil
}

func (a *API) ListFollowUpdates(ctx context.Context, req *connect.Request[libraryv1.ListFollowUpdatesRequest]) (*connect.Response[libraryv1.ListFollowUpdatesResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	filter, err := typefilter.Resolve("", req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, mapErr(ErrBadMediaType)
	}
	if filter.Empty {
		return connect.NewResponse(&libraryv1.ListFollowUpdatesResponse{Items: []*libraryv1.FollowUpdate{}}), nil
	}
	rows, err := a.svc.ListFollowUpdates(ctx, uid, filter.Types, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, mapErr(err)
	}
	items := make([]*libraryv1.FollowUpdate, 0, len(rows))
	for _, u := range rows {
		items = append(items, &libraryv1.FollowUpdate{
			Media:          &libraryv1.MediaRef{MediaType: u.Media.MediaType, MediaId: u.Media.MediaID},
			WatchedEpisode: u.Watched, LatestEpisode: u.Latest, NewEpisodes: u.NewCount,
			LatestAt: tsOrNil(u.LatestAt),
		})
	}
	return connect.NewResponse(&libraryv1.ListFollowUpdatesResponse{Items: items}), nil
}

// ---- 片单 ----

func (a *API) ListCollections(ctx context.Context, req *connect.Request[libraryv1.ListCollectionsRequest]) (*connect.Response[libraryv1.ListCollectionsResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	filter, err := typefilter.Resolve("", req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, mapErr(ErrBadMediaType)
	}
	if filter.Empty {
		return connect.NewResponse(&libraryv1.ListCollectionsResponse{Items: []*libraryv1.Collection{}}), nil
	}
	rows, err := a.svc.ListCollections(ctx, uid, req.Msg.GetDomain(), filter.Types)
	if err != nil {
		return nil, mapErr(err)
	}
	items := make([]*libraryv1.Collection, 0, len(rows))
	for i := range rows {
		items = append(items, collectionToProto(&rows[i]))
	}
	return connect.NewResponse(&libraryv1.ListCollectionsResponse{Items: items}), nil
}

func (a *API) CreateCollection(ctx context.Context, req *connect.Request[libraryv1.CreateCollectionRequest]) (*connect.Response[libraryv1.CreateCollectionResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	v, err := a.svc.CreateCollection(ctx, uid, req.Msg.GetName())
	if err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&libraryv1.CreateCollectionResponse{Collection: collectionToProto(v)}), nil
}

func (a *API) GetCollection(ctx context.Context, req *connect.Request[libraryv1.GetCollectionRequest]) (*connect.Response[libraryv1.GetCollectionResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	filter, err := typefilter.Resolve("", req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, mapErr(ErrBadMediaType)
	}
	types := filter.Types
	if filter.Empty {
		// 给了集合但一类都不认识: 原样下传, 匹配不到任何成员 ⇒ 片单本身照常返回、成员为空 (⛔ 不退化成"不过滤")
		types = req.Msg.GetMediaTypes()
	}
	v, items, total, err := a.svc.GetCollection(ctx, uid, req.Msg.GetId(), types,
		int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&libraryv1.GetCollectionResponse{
		Collection: collectionToProto(v), Items: refsToProto(items), Total: total,
	}), nil
}

func (a *API) UpdateCollection(ctx context.Context, req *connect.Request[libraryv1.UpdateCollectionRequest]) (*connect.Response[libraryv1.UpdateCollectionResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	v, err := a.svc.UpdateCollection(ctx, uid, req.Msg.GetId(), req.Msg.GetName(),
		req.Msg.GetSetShareable(), req.Msg.GetIsShareable())
	if err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&libraryv1.UpdateCollectionResponse{Collection: collectionToProto(v)}), nil
}

func (a *API) DeleteCollection(ctx context.Context, req *connect.Request[libraryv1.DeleteCollectionRequest]) (*connect.Response[libraryv1.DeleteCollectionResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	if err := a.svc.DeleteCollection(ctx, uid, req.Msg.GetId()); err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&libraryv1.DeleteCollectionResponse{}), nil
}

func (a *API) AddItem(ctx context.Context, req *connect.Request[libraryv1.AddItemRequest]) (*connect.Response[libraryv1.AddItemResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	m := req.Msg.GetMedia()
	if err := a.svc.AddItem(ctx, uid, req.Msg.GetCollectionId(), m.GetMediaType(), m.GetMediaId()); err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&libraryv1.AddItemResponse{}), nil
}

func (a *API) RemoveItem(ctx context.Context, req *connect.Request[libraryv1.RemoveItemRequest]) (*connect.Response[libraryv1.RemoveItemResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	m := req.Msg.GetMedia()
	if err := a.svc.RemoveItem(ctx, uid, req.Msg.GetCollectionId(), m.GetMediaType(), m.GetMediaId()); err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&libraryv1.RemoveItemResponse{}), nil
}

// ---- helper ----

func collectionToProto(v *CollectionView) *libraryv1.Collection {
	if v == nil || v.Collection == nil {
		return nil
	}
	kind := libraryv1.CollectionKind_COLLECTION_KIND_MANUAL
	if v.Kind == KindAuto {
		kind = libraryv1.CollectionKind_COLLECTION_KIND_AUTO
	}
	p := &libraryv1.Collection{
		Id: v.ID, Name: v.Name, Kind: kind,
		ItemCount: int32(v.ItemCount), IsShareable: v.IsShareable,
		Preview: refsToProto(v.Preview), UpdatedAt: timestamppb.New(v.UpdatedAt),
	}
	if v.AutoKey != nil {
		p.AutoKey = *v.AutoKey
	}
	// ⛔ 只在开了分享时才带 token —— 关掉分享后仍返回它, 等于分享其实没收回。
	if v.IsShareable && v.ShareToken != nil {
		p.ShareToken = *v.ShareToken
	}
	return p
}

func refsToProto(refs []MediaRef) []*libraryv1.MediaRef {
	out := make([]*libraryv1.MediaRef, 0, len(refs))
	for _, r := range refs {
		out = append(out, &libraryv1.MediaRef{MediaType: r.MediaType, MediaId: r.MediaID})
	}
	return out
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, ErrAutoImmutable):
		return connect.NewError(connect.CodePermissionDenied, err)
	case errors.Is(err, ErrBadMediaType), errors.Is(err, ErrNotFollowable), errors.Is(err, ErrBadMediaID),
		errors.Is(err, ErrEmptyName), errors.Is(err, ErrNameTooLong):
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	// ⚠️ 未知错误不透出原文 —— DB 报错里可能带表名与 SQL 片段。
	// ⛔ 但必须【留痕】: 2026-09-10 的那个 500 (GET /me/collections/-1) 之所以
	// 难查, 正是因为这里把真实错误吞掉了 —— 客户端只看到"内部错误",
	// 而日志里也没有。不透出给调用者 ≠ 不记录。
	slog.Warn("library 未知错误 (已按内部错误返回)", "err", err)
	return connect.NewError(connect.CodeInternal, errors.New("library 服务内部错误"))
}

func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	raw := req.Header().Get(MetadataKeyUserID)
	if raw == "" {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New("缺少 "+MetadataKeyUserID+" header (gateway 应注入)"))
	}
	uid, err := binuuid.Parse(raw)
	if err != nil {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			fmt.Errorf("%s 不是合法 UUID: %s", MetadataKeyUserID, raw))
	}
	// ⛔ 零值 UUID 不属于任何人 —— 放行它会让一堆片单归到同一个"无人"账下。
	if uid.IsZero() {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New(MetadataKeyUserID+" 是零值 UUID"))
	}
	return uid, nil
}

// tsOrNil 把 RFC3339 串转成 Timestamp; 空串或解析失败返回 nil。
//
// ⚠️ 解析失败返回 nil 而不是零值时间 —— 零值会被客户端渲染成 1970 年,
// ⛔ 那比"没有这个字段"更糟。
func tsOrNil(s string) *timestamppb.Timestamp {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return timestamppb.New(t)
}
