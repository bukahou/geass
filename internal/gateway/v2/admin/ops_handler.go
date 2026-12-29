package admin

import (
	"context"
	"fmt"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 后台的运维页: 缓存与操作记录, 下游 admin 服务; 发信, 下游 user 服务。

// cacheKeyTag 标签库, 各类共用的那一份; 其余的 key 就是媒体类型。
const cacheKeyTag = "tag"

func toCacheKey(resource string) (api.AdminCacheKey, error) {
	if resource == cacheKeyTag {
		return api.AdminCacheKeyTag, nil
	}
	if key := api.AdminCacheKey(shared.ContractMediaType(resource)); key.Valid() {
		return key, nil
	}
	return "", fmt.Errorf("不认识的缓存: %q", resource)
}

var cacheStates = map[adminv1.CacheState]api.AdminCacheState{
	adminv1.CacheState_CACHE_STATE_OK:          api.AdminCacheStateOk,
	adminv1.CacheState_CACHE_STATE_UNREACHABLE: api.AdminCacheStateUnreachable,
	adminv1.CacheState_CACHE_STATE_OFF:         api.AdminCacheStateDisabled,
}

// GetAdminCache GET /api/v2/admin/cache —— 缓存的状态与条数。
func (h *Handler) GetAdminCache(ctx context.Context, _ api.GetAdminCacheRequestObject) (api.GetAdminCacheResponseObject, error) {
	resp, err := h.report.GetCacheReport(ctx, client.NewMediaRequest(ctx, &adminv1.GetCacheReportRequest{}))
	if err != nil {
		return nil, err
	}
	m := resp.Msg
	state, ok := cacheStates[m.GetState()]
	if !ok {
		return nil, fmt.Errorf("不认识的缓存状态: %v", m.GetState())
	}
	out := api.AdminCacheReport{
		GeneratedAt: m.GetGeneratedAt().AsTime(), State: state, Groups: make([]api.AdminCacheGroup, 0, len(m.GetGroups())), UncachedTypes: contractTypes(m.GetUncachedTypes()),
		TotalEntries: m.TotalKeys, HitPercent: m.HitPercent, TtlHours: m.GetTtlHours(),
	}
	for _, g := range m.GetGroups() {
		key, err := toCacheKey(g.GetResource())
		if err != nil {
			return nil, err
		}
		out.Groups = append(out.Groups, api.AdminCacheGroup{Key: key, Entries: g.Keys, LatestAddedAt: timePtr(g.GetLatestAddedAt())})
	}
	return api.GetAdminCache200JSONResponse(out), nil
}

// GetAdminMail GET /api/v2/admin/mail —— 发信的情况, 下游 user 服务。
func (h *Handler) GetAdminMail(ctx context.Context, _ api.GetAdminMailRequestObject) (api.GetAdminMailResponseObject, error) {
	resp, err := h.user.GetMailReport(ctx, client.NewMediaRequest(ctx, &userv1.GetMailReportRequest{}))
	if err != nil {
		return nil, err
	}
	m := resp.Msg
	out := api.AdminMailReport{
		GeneratedAt: m.GetGeneratedAt().AsTime(), Enabled: m.GetEnabled(), WindowDays: m.GetWindowDays(), Sent: m.GetSent(), Failed: m.GetFailed(),
		LastSentAt: timePtr(m.GetLastSentAt()), RecentFailures: make([]api.AdminUndeliveredLetter, 0, len(m.GetRecentFailures())),
	}
	for _, l := range m.GetRecentFailures() {
		out.RecentFailures = append(out.RecentFailures, toUndelivered(l))
	}
	return api.GetAdminMail200JSONResponse(out), nil
}

func toUndelivered(l *userv1.UndeliveredLetter) api.AdminUndeliveredLetter {
	return api.AdminUndeliveredLetter{At: l.GetAt().AsTime(), Letter: l.GetLetter(), Reason: l.GetReason()}
}

// toMailFailures 总览的「需要处理」用; 近几天没有没寄出的就是 nil。
func toMailFailures(m *userv1.GetMailReportResponse) *api.AdminMailFailures {
	if m.GetFailed() == 0 || len(m.GetRecentFailures()) == 0 {
		return nil
	}
	return &api.AdminMailFailures{WindowDays: m.GetWindowDays(), Count: m.GetFailed(), Latest: toUndelivered(m.GetRecentFailures()[0])}
}

func (h *Handler) purgeCache(ctx context.Context, resource string) (api.AdminCachePurged, error) {
	resp, err := h.report.PurgeMediaCache(ctx, client.NewMediaRequest(ctx, &adminv1.PurgeMediaCacheRequest{Resource: resource}))
	if err != nil {
		return api.AdminCachePurged{}, err
	}
	return api.AdminCachePurged{Deleted: resp.Msg.GetDeletedKeys(), Recorded: resp.Msg.GetRecorded()}, nil
}

// PurgeAdminCache DELETE /api/v2/admin/cache —— 清掉主站的全部缓存。
func (h *Handler) PurgeAdminCache(ctx context.Context, _ api.PurgeAdminCacheRequestObject) (api.PurgeAdminCacheResponseObject, error) {
	out, err := h.purgeCache(ctx, "")
	if err != nil {
		return nil, err
	}
	return api.PurgeAdminCache200JSONResponse(out), nil
}

// PurgeAdminCacheGroup DELETE /api/v2/admin/cache/{cacheKey} —— 清掉一份。
func (h *Handler) PurgeAdminCacheGroup(ctx context.Context, req api.PurgeAdminCacheGroupRequestObject) (api.PurgeAdminCacheGroupResponseObject, error) {
	resource := cacheKeyTag
	if req.CacheKey != api.AdminCacheKeyTag {
		// ⛔ 认不出的不能落成空串: 下游把空串当成「清全部」
		if resource = shared.DownstreamMediaType(api.MediaType(req.CacheKey)); !req.CacheKey.Valid() || resource == "" {
			return nil, shared.BadRequest("不认识的缓存: " + string(req.CacheKey))
		}
	}
	out, err := h.purgeCache(ctx, resource)
	if err != nil {
		return nil, err
	}
	return api.PurgeAdminCacheGroup200JSONResponse(out), nil
}

var operationKinds = map[api.AdminOperationKind]adminv1.OperationKind{
	api.AdminOperationKindQuality: adminv1.OperationKind_OPERATION_KIND_QUALITY,
	api.AdminOperationKindWork:    adminv1.OperationKind_OPERATION_KIND_WORK,
	api.AdminOperationKindAccount: adminv1.OperationKind_OPERATION_KIND_ACCOUNT,
	api.AdminOperationKindCache:   adminv1.OperationKind_OPERATION_KIND_CACHE,
}

// ListAdminOperations GET /api/v2/admin/operations —— 操作记录。
func (h *Handler) ListAdminOperations(ctx context.Context, req api.ListAdminOperationsRequestObject) (api.ListAdminOperationsResponseObject, error) {
	in := &adminv1.ListOperationsRequest{Page: pageOrFirst(req.Params.Page)}
	if req.Params.Kind != nil {
		kind, ok := operationKinds[*req.Params.Kind]
		if !ok {
			return nil, shared.BadRequest("不认识的分类")
		}
		in.Kind = kind
	}
	resp, err := h.report.ListOperations(ctx, client.NewMediaRequest(ctx, in))
	if err != nil {
		return nil, err
	}
	m := resp.Msg
	out := api.AdminOperationPage{Total: m.GetTotal(), Page: in.Page, PageSize: m.GetPageSize(), PageCount: m.GetPageCount(), Items: make([]api.AdminOperation, 0, len(m.GetOperations()))}
	for _, op := range m.GetOperations() {
		out.Items = append(out.Items, toOperation(op))
	}
	return api.ListAdminOperations200JSONResponse(out), nil
}

// GetAdminOperation GET /api/v2/admin/operations/{operationId} —— 展开一次操作。
func (h *Handler) GetAdminOperation(ctx context.Context, req api.GetAdminOperationRequestObject) (api.GetAdminOperationResponseObject, error) {
	resp, err := h.report.GetOperation(ctx, client.NewMediaRequest(ctx, &adminv1.GetOperationRequest{Id: req.OperationId.String()}))
	if err != nil {
		return nil, err
	}
	out := api.AdminOperationDetail{Items: make([]api.AdminOperationItem, 0, len(resp.Msg.GetDetails()))}
	for _, d := range resp.Msg.GetDetails() {
		item := api.AdminOperationItem{Subject: toOperationSubject(d.GetSubject()), Changes: make([]api.AdminOperationChange, 0, len(d.GetChanges()))}
		for _, c := range d.GetChanges() {
			item.Changes = append(item.Changes, api.AdminOperationChange{Label: c.GetLabel(), Before: c.GetBefore(), After: c.GetAfter()})
		}
		out.Items = append(out.Items, item)
	}
	return api.GetAdminOperation200JSONResponse(out), nil
}

func toOperation(op *adminv1.Operation) api.AdminOperation {
	out := api.AdminOperation{
		Id: parseUUID(op.GetId()), Lead: op.GetLead(), Tail: op.GetTail(), At: op.GetAt().AsTime(), SubjectCount: op.GetSubjectCount(),
		Actor:    api.AdminOperationActor{UserId: parseUUID(op.GetActor().GetUserId()), Name: shared.OptStr(op.GetActor().GetName()), AvatarUrl: shared.OptStr(op.GetActor().GetAvatarUrl())},
		Subjects: make([]api.AdminOperationSubject, 0, len(op.GetSubjects())),
	}
	if kind, ok := contractKey(operationKinds, op.GetKind()); ok {
		out.Kind = &kind
	}
	for _, s := range op.GetSubjects() {
		out.Subjects = append(out.Subjects, toOperationSubject(s))
	}
	return out
}

// toOperationSubject 记录里的东西可能早就没有了, 认不出的当成 other, ⛔ 不让一条旧记录打不开整页。
func toOperationSubject(s *adminv1.OperationSubject) api.AdminOperationSubject {
	out := api.AdminOperationSubject{Kind: api.AdminOperationSubjectKindOther, Name: s.GetName(), Gone: s.GetGone()}
	switch s.GetKind() {
	case adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_WORK:
		mt := shared.ContractMediaType(s.GetMediaType())
		if mt == "" {
			// 认不出类型就不知道是不是私密作品, 按私密的算: 标题会被「隐藏」开关遮住
			out.Private = true
			return out
		}
		out.Kind, out.MediaType, out.MediaId, out.Private = api.AdminOperationSubjectKindWork, &mt, ptr(s.GetMediaId()), shared.IsAdultType(mt)
	case adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_ACCOUNT:
		out.Kind, out.UserId = api.AdminOperationSubjectKindAccount, optUUID(s.GetUserId())
	case adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_ADDRESS:
		out.Kind = api.AdminOperationSubjectKindAddress
	case adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_CACHE:
		if s.GetName() == "" {
			out.Kind = api.AdminOperationSubjectKindCache
		} else if key, err := toCacheKey(s.GetName()); err == nil {
			out.Kind, out.CacheKey = api.AdminOperationSubjectKindCache, &key
		}
	}
	return out
}
