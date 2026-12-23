package admin

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/identity"
)

// 「用户」「运维」两页要的: 账号的观看、缓存、操作记录。

// PurgeMediaCache 清缓存 (旧后台与新后台都走这里), 并记进操作记录。
func (a *API) PurgeMediaCache(ctx context.Context, req *connect.Request[adminv1.PurgeMediaCacheRequest]) (*connect.Response[adminv1.PurgeMediaCacheResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	actor, err := identity.UserIDFromHeader(req.Header())
	if err != nil {
		return nil, err
	}
	n, recorded, err := a.svc.PurgeCacheAs(ctx, actor, req.Msg.Resource)
	if err != nil {
		if errors.Is(err, ErrCacheUnavailable) {
			return nil, connect.NewError(connect.CodeUnavailable, err)
		}
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	// 审计: 谁清了哪类缓存、删了多少 (resource 为空 = 整个 media 缓存)
	slog.InfoContext(ctx, "审计: 清除媒体缓存",
		"event", "media_cache.purged", "operator_id", actor.String(), "resource", req.Msg.Resource, "deleted_keys", n, "recorded", recorded)
	return connect.NewResponse(&adminv1.PurgeMediaCacheResponse{DeletedKeys: n, Recorded: recorded}), nil
}

func parseUserID(raw string) (binuuid.ID, error) {
	id, err := binuuid.Parse(raw)
	if err != nil || id.IsZero() {
		return binuuid.Nil, connect.NewError(connect.CodeInvalidArgument, errors.New("账号编号不是合法的 UUID"))
	}
	return id, nil
}

func watchingToProto(w AccountWatching) *adminv1.AccountWatching {
	return &adminv1.AccountWatching{UserId: w.UserID.String(), Seconds: w.Seconds, LastWatchedAt: optTimestamp(w.LastWatchedAt)}
}

// ListAccountWatching 账号列表上的观看两列。
func (a *API) ListAccountWatching(ctx context.Context, req *connect.Request[adminv1.ListAccountWatchingRequest]) (*connect.Response[adminv1.ListAccountWatchingResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	ids := make([]binuuid.ID, len(req.Msg.GetUserIds()))
	for i, raw := range req.Msg.GetUserIds() {
		var err error
		if ids[i], err = parseUserID(raw); err != nil {
			return nil, err
		}
	}
	out, err := a.reports.AccountsWatching(ctx, ids)
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.ListAccountWatchingResponse{RecentViewers: out.RecentViewers, RecentDays: recentViewerDays}
	for _, w := range out.Accounts {
		resp.Accounts = append(resp.Accounts, watchingToProto(w))
	}
	return connect.NewResponse(resp), nil
}

// GetAccountActivity 账号侧板上与片库有关的部分。
func (a *API) GetAccountActivity(ctx context.Context, req *connect.Request[adminv1.GetAccountActivityRequest]) (*connect.Response[adminv1.GetAccountActivityResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	id, err := parseUserID(req.Msg.GetUserId())
	if err != nil {
		return nil, err
	}
	out, err := a.reports.AccountActivity(ctx, id)
	if err != nil {
		return nil, workError(ctx, err)
	}
	return connect.NewResponse(&adminv1.GetAccountActivityResponse{
		Watching: watchingToProto(out.AccountWatching), WatchedWorks: out.WatchedWorks, Favorites: out.Favorites,
		RecentWatches: watchedWorksToProto(out.RecentWatches), RecentDays: recentWatchDays,
	}), nil
}

var cacheStates = map[cacheState]adminv1.CacheState{
	cacheOK: adminv1.CacheState_CACHE_STATE_OK, cacheUnreachable: adminv1.CacheState_CACHE_STATE_UNREACHABLE, cacheOff: adminv1.CacheState_CACHE_STATE_OFF,
}

// GetCacheReport 运维页的缓存部分。
func (a *API) GetCacheReport(ctx context.Context, req *connect.Request[adminv1.GetCacheReportRequest]) (*connect.Response[adminv1.GetCacheReportResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	r, err := a.svc.CacheReport(ctx)
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.GetCacheReportResponse{
		State: cacheStates[r.State], UncachedTypes: r.Uncached, TotalKeys: r.TotalKeys, HitPercent: r.HitPercent,
		TtlHours: int32((r.TTL + time.Hour - 1) / time.Hour), GeneratedAt: timestamppb.Now(),
	}
	for _, g := range r.Groups {
		resp.Groups = append(resp.Groups, &adminv1.CacheGroup{Resource: g.Resource, Keys: g.Keys, LatestAddedAt: optTimestamp(g.LatestAddedAt)})
	}
	return connect.NewResponse(resp), nil
}

var operationKinds = map[adminv1.OperationKind]operationKind{
	adminv1.OperationKind_OPERATION_KIND_UNSPECIFIED: 0,
	adminv1.OperationKind_OPERATION_KIND_QUALITY:     operationQuality,
	adminv1.OperationKind_OPERATION_KIND_WORK:        operationWork,
	adminv1.OperationKind_OPERATION_KIND_ACCOUNT:     operationAccount,
	adminv1.OperationKind_OPERATION_KIND_CACHE:       operationCache,
}

var operationKindEnums = func() map[operationKind]adminv1.OperationKind {
	out := map[operationKind]adminv1.OperationKind{}
	for enum, kind := range operationKinds {
		out[kind] = enum
	}
	return out
}()

var subjectKindEnums = map[subjectKind]adminv1.OperationSubjectKind{
	subjectWork:    adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_WORK,
	subjectAccount: adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_ACCOUNT,
	subjectAddress: adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_ADDRESS,
	subjectCache:   adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_CACHE,
}

func subjectToProto(s OperationSubject) *adminv1.OperationSubject {
	out := &adminv1.OperationSubject{Kind: subjectKindEnums[s.Kind], Name: s.Name, Gone: s.Gone}
	switch s.Kind {
	case subjectWork:
		out.MediaType, out.MediaId = s.Work.MediaType, s.Work.ID
	case subjectAccount:
		out.UserId = s.UserID.String()
	}
	return out
}

// ListOperations 操作记录。
func (a *API) ListOperations(ctx context.Context, req *connect.Request[adminv1.ListOperationsRequest]) (*connect.Response[adminv1.ListOperationsResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	kind, ok := operationKinds[req.Msg.GetKind()]
	if !ok {
		return nil, workError(ctx, invalidQueryError("不认识的分类"))
	}
	page, err := a.svc.ListOperations(ctx, kind, req.Msg.GetPage())
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.ListOperationsResponse{Total: page.Total, PageSize: operationPageSize, PageCount: page.PageCount}
	for _, op := range page.Operations {
		out := &adminv1.Operation{
			Id: op.OperationID.String(), Kind: operationKindEnums[op.Kind], Lead: op.Lead, Tail: op.Tail,
			Actor: &adminv1.OperationActor{UserId: op.ActorID.String()}, At: timestamppb.New(op.At), SubjectCount: op.operationHead.Subjects,
		}
		if op.Actor != nil {
			out.Actor.Name, out.Actor.AvatarUrl = op.Actor.Name, op.Actor.AvatarURL
		}
		for _, subject := range op.Samples {
			out.Subjects = append(out.Subjects, subjectToProto(subject))
		}
		resp.Operations = append(resp.Operations, out)
	}
	return connect.NewResponse(resp), nil
}

// GetOperation 展开一次操作。
func (a *API) GetOperation(ctx context.Context, req *connect.Request[adminv1.GetOperationRequest]) (*connect.Response[adminv1.GetOperationResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	id, err := binuuid.Parse(req.Msg.GetId())
	if err != nil || id.IsZero() {
		return nil, workError(ctx, invalidQueryError("操作编号不是合法的 UUID"))
	}
	details, err := a.svc.GetOperation(ctx, id)
	if errors.Is(err, ErrOperationNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.GetOperationResponse{}
	for _, d := range details {
		out := &adminv1.OperationDetail{Subject: subjectToProto(d.Subject)}
		for _, c := range d.Changes {
			out.Changes = append(out.Changes, &adminv1.OperationChange{Label: c.Label, Before: c.Before, After: c.After})
		}
		resp.Details = append(resp.Details, out)
	}
	return connect.NewResponse(resp), nil
}
