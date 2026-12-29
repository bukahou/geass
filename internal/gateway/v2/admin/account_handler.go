package admin

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"golang.org/x/sync/errgroup"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 后台的用户页与账号侧板: 账号、权限、设备由 user 服务给, 观看由 admin 服务给, 在这里合起来。
// 能不能改、为什么不能都是下游判断的, 这里不另判。

// protectedCodes 「这个账号的这一项不能改」的原因 → 对外的错误码。
var protectedCodes = map[userv1.ProtectionReason]string{
	userv1.ProtectionReason_PROTECTION_REASON_SELF:     "account_protected_self",
	userv1.ProtectionReason_PROTECTION_REASON_WILDCARD: "account_protected_wildcard",
	userv1.ProtectionReason_PROTECTION_REASON_MANAGER:  "account_protected_manager",
}

const protectedStatusCode = 412 // 与 connect 的 failed_precondition 对外的状态码相同

// toProtected 下游说「这一项不能改」时翻成响应体; 不是这种错误给 nil。
func toProtected(err error) *api.Error {
	var e *connect.Error
	if !errors.As(err, &e) || e.Code() != connect.CodeFailedPrecondition {
		return nil
	}
	for _, d := range e.Details() {
		value, detailErr := d.Value()
		if detailErr != nil {
			continue
		}
		if protected, ok := value.(*userv1.AccountProtected); ok {
			if code := protectedCodes[protected.GetReason()]; code != "" {
				return &api.Error{Code: code, Message: e.Message()}
			}
		}
	}
	return nil
}

func pageOrFirst(page *int32) int32 {
	if page == nil {
		return 1
	}
	return *page
}

var accountFilters = map[api.AdminAccountFilter]userv1.AccountFilter{
	api.AdminAccountFilterAll:        userv1.AccountFilter_ACCOUNT_FILTER_ALL,
	api.AdminAccountFilterPrivileged: userv1.AccountFilter_ACCOUNT_FILTER_PRIVILEGED,
	api.AdminAccountFilterBlocked:    userv1.AccountFilter_ACCOUNT_FILTER_BLOCKED,
}

// ListAdminAccounts GET /api/v2/admin/accounts —— 用户页。
func (h *Handler) ListAdminAccounts(ctx context.Context, req api.ListAdminAccountsRequestObject) (api.ListAdminAccountsResponseObject, error) {
	filter := api.AdminAccountFilterAll
	if req.Params.Filter != nil {
		filter = *req.Params.Filter
	}
	downstream, ok := accountFilters[filter]
	if !ok {
		return nil, shared.BadRequest("不认识的账号筛选")
	}
	page := pageOrFirst(req.Params.Page)
	if page < 1 {
		return nil, shared.BadRequest("页码从 1 开始")
	}
	accounts, err := h.user.ListAccounts(ctx, client.NewMediaRequest(ctx, &userv1.ListAccountsRequest{Filter: downstream, Page: page}))
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(accounts.Msg.GetAccounts()))
	for i, a := range accounts.Msg.GetAccounts() {
		ids[i] = a.GetProfile().GetId()
	}
	watching, err := h.report.ListAccountWatching(ctx, client.NewMediaRequest(ctx, &adminv1.ListAccountWatchingRequest{UserIds: ids}))
	if err != nil {
		return nil, err
	}
	return api.ListAdminAccounts200JSONResponse(toAccountPage(filter, page, accounts.Msg, watching.Msg)), nil
}

// FindAdminAccount GET /api/v2/admin/accounts/lookup —— 顶栏搜索里输的正好是一个人的名字。
func (h *Handler) FindAdminAccount(ctx context.Context, req api.FindAdminAccountRequestObject) (api.FindAdminAccountResponseObject, error) {
	resp, err := h.user.FindAccount(ctx, client.NewMediaRequest(ctx, &userv1.FindAccountRequest{Name: req.Params.Name}))
	if err != nil {
		return nil, err
	}
	return api.FindAdminAccount200JSONResponse(api.AdminAccountMatch{UserId: optUUID(resp.Msg.GetUserId())}), nil
}

// noStore 带着设定码的回答: 哪一层都不许存。
const noStore = "no-store"

// CreateAdminAccount POST /api/v2/admin/accounts —— 新建一个本站账号, 并拿到它的设定码。
func (h *Handler) CreateAdminAccount(ctx context.Context, req api.CreateAdminAccountRequestObject) (api.CreateAdminAccountResponseObject, error) {
	resp, err := h.user.CreateAccount(ctx, client.NewMediaRequest(ctx, &userv1.CreateAccountRequest{
		Username: req.Body.Username, Name: strOrEmpty(req.Body.Name), Email: strOrEmpty(req.Body.Email), EmailVerified: req.Body.EmailVerified,
	}))
	if err != nil {
		return nil, err
	}
	return api.CreateAdminAccount201JSONResponse{
		Body:    api.AdminCreatedAccount{Account: toAccountBrief(resp.Msg.GetAccount()), SetupCode: toSetupCode(resp.Msg.GetSetupCode())},
		Headers: api.CreateAdminAccount201ResponseHeaders{CacheControl: ptr(noStore)},
	}, nil
}

// IssueAdminSetupCode POST /api/v2/admin/accounts/{userId}/setup-code —— 发设定码 (设过密码的就是重置)。
func (h *Handler) IssueAdminSetupCode(ctx context.Context, req api.IssueAdminSetupCodeRequestObject) (api.IssueAdminSetupCodeResponseObject, error) {
	resp, err := h.user.IssueSetupCode(ctx, client.NewMediaRequest(ctx, &userv1.IssueSetupCodeRequest{
		UserId: req.UserId.String(), SuspectedCompromise: req.Body.SuspectedCompromise,
	}))
	if protected := toProtected(err); protected != nil {
		return api.IssueAdminSetupCodedefaultJSONResponse{Body: *protected, StatusCode: protectedStatusCode}, nil
	}
	if err != nil {
		return nil, err
	}
	code := toSetupCode(resp.Msg.GetSetupCode())
	if code == nil { // 下游没给码却说成功: 不能装作发出去了
		return nil, connect.NewError(connect.CodeInternal, errors.New("下游没有给设定码"))
	}
	out := api.AdminIssuedSetupCode{SetupCode: *code}
	if r := resp.Msg.GetRevoked(); r != nil {
		out.Revoked = &api.AdminDevicesRevoked{Revoked: r.GetRevoked(), AtOnce: r.GetAtOnce(), AccessMinutes: r.GetAccessMinutes()}
	}
	return api.IssueAdminSetupCode200JSONResponse{Body: out, Headers: api.IssueAdminSetupCode200ResponseHeaders{CacheControl: ptr(noStore)}}, nil
}

// GetAdminAccount GET /api/v2/admin/accounts/{userId} —— 账号侧板。
func (h *Handler) GetAdminAccount(ctx context.Context, req api.GetAdminAccountRequestObject) (api.GetAdminAccountResponseObject, error) {
	var (
		account  *connect.Response[userv1.GetAccountResponse]
		activity *connect.Response[adminv1.GetAccountActivityResponse]
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		account, err = h.user.GetAccount(gctx, client.NewMediaRequest(gctx, &userv1.GetAccountRequest{UserId: req.UserId.String()}))
		return err
	})
	g.Go(func() (err error) {
		activity, err = h.report.GetAccountActivity(gctx, client.NewMediaRequest(gctx, &adminv1.GetAccountActivityRequest{UserId: req.UserId.String()}))
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return api.GetAdminAccount200JSONResponse(toAccountDetail(account.Msg, activity.Msg)), nil
}

// RevokeAdminAccountSession DELETE /api/v2/admin/accounts/{userId}/sessions/{sessionId} —— 让一台设备退出。
func (h *Handler) RevokeAdminAccountSession(ctx context.Context, req api.RevokeAdminAccountSessionRequestObject) (api.RevokeAdminAccountSessionResponseObject, error) {
	resp, err := h.user.RevokeAccountDevice(ctx, client.NewMediaRequest(ctx, &userv1.RevokeAccountDeviceRequest{UserId: req.UserId.String(), SessionId: req.SessionId}))
	if protected := toProtected(err); protected != nil {
		return api.RevokeAdminAccountSessiondefaultJSONResponse{Body: *protected, StatusCode: protectedStatusCode}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.RevokeAdminAccountSession200JSONResponse(api.AdminDeviceRevoked{AccessMinutes: resp.Msg.GetAccessMinutes()}), nil
}

// RevokeAdminAccountSessions DELETE /api/v2/admin/accounts/{userId}/sessions —— 全部设备退出。
func (h *Handler) RevokeAdminAccountSessions(ctx context.Context, req api.RevokeAdminAccountSessionsRequestObject) (api.RevokeAdminAccountSessionsResponseObject, error) {
	resp, err := h.user.RevokeAccountDevices(ctx, client.NewMediaRequest(ctx, &userv1.RevokeAccountDevicesRequest{UserId: req.UserId.String()}))
	if protected := toProtected(err); protected != nil {
		return api.RevokeAdminAccountSessionsdefaultJSONResponse{Body: *protected, StatusCode: protectedStatusCode}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.RevokeAdminAccountSessions200JSONResponse(api.AdminDevicesRevoked{
		Revoked: resp.Msg.GetRevoked(), AtOnce: resp.Msg.GetAtOnce(), AccessMinutes: resp.Msg.GetAccessMinutes(),
	}), nil
}

var loginResults = map[api.AdminLoginResult]userv1.LoginResult{
	api.AdminLoginResultSucceeded: userv1.LoginResult_LOGIN_RESULT_SUCCEEDED,
	api.AdminLoginResultFailed:    userv1.LoginResult_LOGIN_RESULT_FAILED,
}

// ListAdminLogins GET /api/v2/admin/logins —— 登录记录页, 连同现在锁着的。
func (h *Handler) ListAdminLogins(ctx context.Context, req api.ListAdminLoginsRequestObject) (api.ListAdminLoginsResponseObject, error) {
	in := &userv1.ListLoginAttemptsRequest{Page: pageOrFirst(req.Params.Page)}
	if in.Page < 1 {
		return nil, shared.BadRequest("页码从 1 开始")
	}
	if req.Params.Result != nil {
		result, ok := loginResults[*req.Params.Result]
		if !ok {
			return nil, shared.BadRequest("不认识的登录结果")
		}
		in.Result = result
	}
	if req.Params.User != nil {
		in.UserId = req.Params.User.String()
	}
	var (
		attempts *connect.Response[userv1.ListLoginAttemptsResponse]
		lockouts *connect.Response[userv1.ListLockoutsResponse]
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		attempts, err = h.user.ListLoginAttempts(gctx, client.NewMediaRequest(gctx, in))
		return err
	})
	g.Go(func() (err error) {
		lockouts, err = h.user.ListLockouts(gctx, client.NewMediaRequest(gctx, &userv1.ListLockoutsRequest{}))
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return api.ListAdminLogins200JSONResponse(toLoginPage(in.Page, attempts.Msg, lockouts.Msg)), nil
}

func (h *Handler) releaseLockout(ctx context.Context, in *userv1.ReleaseLockoutRequest) (api.AdminLockoutReleased, error) {
	resp, err := h.user.ReleaseLockout(ctx, client.NewMediaRequest(ctx, in))
	if err != nil {
		return api.AdminLockoutReleased{}, err
	}
	return api.AdminLockoutReleased{Released: resp.Msg.GetReleased()}, nil
}

// ReleaseAdminAccountLockout DELETE /api/v2/admin/lockouts/accounts/{userId} —— 提前解开账号的锁定。
func (h *Handler) ReleaseAdminAccountLockout(ctx context.Context, req api.ReleaseAdminAccountLockoutRequestObject) (api.ReleaseAdminAccountLockoutResponseObject, error) {
	out, err := h.releaseLockout(ctx, &userv1.ReleaseLockoutRequest{Target: &userv1.ReleaseLockoutRequest_UserId{UserId: req.UserId.String()}})
	if err != nil {
		return nil, err
	}
	return api.ReleaseAdminAccountLockout200JSONResponse(out), nil
}

// ReleaseAdminAddressLockout DELETE /api/v2/admin/lockouts/addresses/{ip} —— 提前解开 IP 的锁定。
func (h *Handler) ReleaseAdminAddressLockout(ctx context.Context, req api.ReleaseAdminAddressLockoutRequestObject) (api.ReleaseAdminAddressLockoutResponseObject, error) {
	out, err := h.releaseLockout(ctx, &userv1.ReleaseLockoutRequest{Target: &userv1.ReleaseLockoutRequest_Ip{Ip: req.Ip}})
	if err != nil {
		return nil, err
	}
	return api.ReleaseAdminAddressLockout200JSONResponse(out), nil
}
