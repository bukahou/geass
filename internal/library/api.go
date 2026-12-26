package library

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/bukahou/geass/pkg/identity"
	"github.com/bukahou/geass/pkg/rpcerror"
	"github.com/bukahou/geass/pkg/typefilter"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	"github.com/bukahou/geass/pkg/binuuid"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名。
const MetadataKeyUserID = identity.HeaderUserID

// API 是 LibraryService 的 gRPC handler 层。
type API struct {
	svc   Service
	voice *VoiceQueryService
}

// NewLibraryAPI 构造 handler 层。voice 是音声组合筛选 (只测追番 / 片单的单测可传 nil)。
func NewLibraryAPI(svc Service, voice *VoiceQueryService) *API { return &API{svc: svc, voice: voice} }

var _ libraryv1connect.LibraryServiceHandler = (*API)(nil)

// ---- 追番 ----

func (a *API) Follow(ctx context.Context, req *connect.Request[libraryv1.FollowRequest]) (*connect.Response[libraryv1.FollowResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	m := req.Msg.GetMedia()
	if err := a.svc.Follow(ctx, uid, m.GetMediaType(), m.GetMediaId()); err != nil {
		return nil, mapErr(ctx, err)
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
		return nil, mapErr(ctx, err)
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
		return nil, mapErr(ctx, ErrBadMediaType)
	}
	if filter.Empty {
		return connect.NewResponse(&libraryv1.ListFollowsResponse{Items: []*libraryv1.Follow{}}), nil
	}
	list, err := a.svc.ListFollows(ctx, uid, filter.Types, ListPage{
		Page: int(req.Msg.GetPage()), Size: int(req.Msg.GetPageSize()), After: followPositionFromProto(req.Msg.GetAfter()),
	})
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	items := make([]*libraryv1.Follow, 0, len(list.Items))
	for _, f := range list.Items {
		items = append(items, &libraryv1.Follow{
			Media: &libraryv1.MediaRef{MediaType: f.MediaType, MediaId: f.MediaID},
			Since: timestamppb.New(f.Since),
		})
	}
	return connect.NewResponse(&libraryv1.ListFollowsResponse{Items: items, Total: list.Total, Last: followPositionToProto(list.Last)}), nil
}

// ListFollowableTypes 能追的类型 (followableTypes)。与人无关, 不需要调用者。
func (a *API) ListFollowableTypes(context.Context, *connect.Request[libraryv1.ListFollowableTypesRequest]) (*connect.Response[libraryv1.ListFollowableTypesResponse], error) {
	return connect.NewResponse(&libraryv1.ListFollowableTypesResponse{MediaTypes: followableOf(nil)}), nil
}

func (a *API) CheckFollows(ctx context.Context, req *connect.Request[libraryv1.CheckFollowsRequest]) (*connect.Response[libraryv1.CheckFollowsResponse], error) {
	// 访客, 或不可追的类型 (含本服务白名单外的单曲): 只回答「这个类型能不能追、能不能进片单」, ⛔ 不报错、不查库 ——
	// 不可追的类型不可能有追番记录 (Follow 挡在写入前)。与 favorite.Check 的 favoritable 同一个模式。
	mt := req.Msg.GetMediaType()
	if !IsFollowable(mt) || !identity.HasUser(req.Header()) {
		return connect.NewResponse(&libraryv1.CheckFollowsResponse{FollowedIds: []int64{}, Followable: IsFollowable(mt), Collectable: IsValidMediaType(mt)}), nil
	}
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	ids, err := a.svc.CheckFollows(ctx, uid, mt, req.Msg.GetMediaIds())
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	if ids == nil {
		ids = []int64{}
	}
	return connect.NewResponse(&libraryv1.CheckFollowsResponse{FollowedIds: ids, Followable: true, Collectable: IsValidMediaType(mt)}), nil
}

func (a *API) ListFollowUpdates(ctx context.Context, req *connect.Request[libraryv1.ListFollowUpdatesRequest]) (*connect.Response[libraryv1.ListFollowUpdatesResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	filter, err := typefilter.Resolve("", req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, mapErr(ctx, ErrBadMediaType)
	}
	if filter.Empty {
		return connect.NewResponse(&libraryv1.ListFollowUpdatesResponse{Items: []*libraryv1.FollowUpdate{}}), nil
	}
	updates, err := a.svc.ListFollowUpdates(ctx, uid, filter.Types, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	items := make([]*libraryv1.FollowUpdate, 0, len(updates.Items))
	for _, u := range updates.Items {
		items = append(items, &libraryv1.FollowUpdate{
			Media:          &libraryv1.MediaRef{MediaType: u.Media.MediaType, MediaId: u.Media.MediaID},
			WatchedEpisode: u.Watched, LatestEpisode: u.Latest, NewEpisodes: u.NewCount,
			LatestAt: tsOrNil(u.LatestAt), WatchedUnknown: u.WatchedUnknown,
		})
	}
	return connect.NewResponse(&libraryv1.ListFollowUpdatesResponse{Items: items, FailedMediaTypes: updates.FailedTypes}), nil
}

// ---- 片单 ----

func (a *API) ListCollections(ctx context.Context, req *connect.Request[libraryv1.ListCollectionsRequest]) (*connect.Response[libraryv1.ListCollectionsResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	filter, err := typefilter.Resolve("", req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, mapErr(ctx, ErrBadMediaType)
	}
	if filter.Empty {
		return connect.NewResponse(&libraryv1.ListCollectionsResponse{Items: []*libraryv1.Collection{}}), nil
	}
	var contains *MediaRef
	if m := req.Msg.GetContainsMedia(); m != nil {
		contains = &MediaRef{MediaType: m.GetMediaType(), MediaID: m.GetMediaId()}
	}
	list, err := a.svc.ListCollections(ctx, uid, req.Msg.GetDomain(), filter.Types, contains)
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	items := make([]*libraryv1.Collection, 0, len(list.Items))
	for i := range list.Items {
		items = append(items, collectionToProto(&list.Items[i]))
	}
	return connect.NewResponse(&libraryv1.ListCollectionsResponse{Items: items, FailedAutoKeys: list.FailedAutoKeys}), nil
}

func (a *API) CreateCollection(ctx context.Context, req *connect.Request[libraryv1.CreateCollectionRequest]) (*connect.Response[libraryv1.CreateCollectionResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	v, err := a.svc.CreateCollection(ctx, uid, req.Msg.GetName())
	if err != nil {
		return nil, mapErr(ctx, err)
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
		return nil, mapErr(ctx, ErrBadMediaType)
	}
	types := filter.Types
	if filter.Empty {
		// 给了集合但一类都不认识: 原样下传, 匹配不到任何成员 ⇒ 片单本身照常返回、成员为空 (⛔ 不退化成"不过滤")
		types = req.Msg.GetMediaTypes()
	}
	d, err := a.svc.GetCollection(ctx, uid, req.Msg.GetId(), types, ListPage{
		Page: int(req.Msg.GetPage()), Size: int(req.Msg.GetPageSize()), After: itemPositionFromProto(req.Msg.GetAfter()),
	})
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	return connect.NewResponse(&libraryv1.GetCollectionResponse{
		Collection: collectionToProto(d.View), Items: refsToProto(d.Items), Total: d.Total, Last: itemPositionToProto(d.Last),
	}), nil
}

func (a *API) UpdateCollection(ctx context.Context, req *connect.Request[libraryv1.UpdateCollectionRequest]) (*connect.Response[libraryv1.UpdateCollectionResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	v, err := a.svc.UpdateCollection(ctx, uid, req.Msg.GetId(), req.Msg.GetName())
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	return connect.NewResponse(&libraryv1.UpdateCollectionResponse{Collection: collectionToProto(v)}), nil
}

func (a *API) DeleteCollection(ctx context.Context, req *connect.Request[libraryv1.DeleteCollectionRequest]) (*connect.Response[libraryv1.DeleteCollectionResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	if err := a.svc.DeleteCollection(ctx, uid, req.Msg.GetId()); err != nil {
		return nil, mapErr(ctx, err)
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
		return nil, mapErr(ctx, err)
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
		return nil, mapErr(ctx, err)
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
		ItemCount: int32(v.ItemCount),
		Preview:   refsToProto(v.Preview), UpdatedAt: timestamppb.New(v.UpdatedAt),
	}
	if v.AutoKey != nil {
		p.AutoKey = *v.AutoKey
	}
	p.ContainsMedia = v.ContainsMedia
	return p
}

func refsToProto(refs []MediaRef) []*libraryv1.MediaRef {
	out := make([]*libraryv1.MediaRef, 0, len(refs))
	for _, r := range refs {
		out = append(out, &libraryv1.MediaRef{MediaType: r.MediaType, MediaId: r.MediaID})
	}
	return out
}

func mapErr(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, ErrAutoImmutable):
		return connect.NewError(connect.CodePermissionDenied, err)
	case errors.Is(err, ErrBadMediaType), errors.Is(err, ErrNotFollowable), errors.Is(err, ErrBadMediaID),
		errors.Is(err, ErrEmptyName), errors.Is(err, ErrNameTooLong), errors.Is(err, ErrMediaOutOfTypes),
		errors.Is(err, ErrBadVoiceQuery), errors.Is(err, ErrBadItemPosition), errors.Is(err, ErrBadFollowPosition):
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	// ⚠️ 未知错误不透出原文 —— DB 报错里可能带表名与 SQL 片段。
	// ⛔ 但必须【留痕】: 2026-09-10 的那个 500 (GET /me/collections/-1) 之所以
	// 难查, 正是因为这里把真实错误吞掉了 —— 客户端只看到"内部错误",
	// 而日志里也没有。不透出给调用者 ≠ 不记录。
	// 真实错误与调用栈记在 span 上 (rpcerror); 调用方已断开时不算错误, 只留 DEBUG。
	rpcerror.Helper() // 调用栈从调用 mapErr 的处理函数开始
	rpcErr := rpcerror.InternalMasked(ctx, err, "library 服务内部错误")
	if connect.CodeOf(rpcErr) == connect.CodeCanceled {
		slog.DebugContext(ctx, "library 请求已被调用方取消", "err", err)
		return rpcErr
	}
	slog.WarnContext(ctx, "library 未知错误 (已按内部错误返回)", "err", err)
	return rpcErr
}

// extractUserID 取网关注入的调用者 id (解析规则见 pkg/identity)。
func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	return identity.UserIDFromHeader(req.Header())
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
