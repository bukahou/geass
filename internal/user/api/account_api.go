package api

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"connectrpc.com/connect"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/internal/user/service"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// 管理员对账号做的事 (需 user:manage, 由 service 逐个方法确认)。

// adminTarget 取调用者与要看 / 要改的账号。
func adminTarget(req connect.AnyRequest, target string) (caller, id binuuid.ID, err error) {
	if caller, err = extractUserID(req); err != nil {
		return binuuid.Nil, binuuid.Nil, err
	}
	if id, err = binuuid.Parse(target); err != nil || id.IsZero() {
		return binuuid.Nil, binuuid.Nil, invalidArg(errors.New("账号编号不是合法的 UUID"))
	}
	return caller, id, nil
}

var protectionReasons = map[service.ProtectionReason]userv1.ProtectionReason{
	service.ProtectedSelf:     userv1.ProtectionReason_PROTECTION_REASON_SELF,
	service.ProtectedWildcard: userv1.ProtectionReason_PROTECTION_REASON_WILDCARD,
	service.ProtectedManager:  userv1.ProtectionReason_PROTECTION_REASON_MANAGER,
}

// accountError 不是管理员 → PermissionDenied, 这一项不能改 → FailedPrecondition (带原因), 找不到 → NotFound, 写错了 → InvalidArgument,
// 要先再认证一次 → 与建号、发设定码同一种回答 (AccountFailure)。
func accountError(ctx context.Context, err error) error {
	var protected *service.ProtectedError
	switch {
	case errors.As(err, &protected):
		out := connect.NewError(connect.CodeFailedPrecondition, protected)
		if detail, detailErr := connect.NewErrorDetail(&userv1.AccountProtected{Reason: protectionReasons[protected.Reason]}); detailErr == nil {
			out.AddDetail(detail)
		}
		return out
	case errors.As(err, new(*service.ReauthRequiredError)):
		return accountFailure(ctx, err, flowAdmin)
	case errors.Is(err, service.ErrNotAdmin):
		return permissionDenied(service.ErrNotAdmin)
	case errors.Is(err, service.ErrUserNotFound), errors.Is(err, service.ErrDeviceNotFound):
		return notFound(err)
	case errors.Is(err, service.ErrInvalidPermission), errors.Is(err, service.ErrInvalidStatus):
		return invalidArg(err)
	default:
		return internalErr(ctx, err)
	}
}

func (a *UserAPI) GrantPermission(ctx context.Context, req *connect.Request[userv1.GrantPermissionRequest]) (*connect.Response[userv1.GrantPermissionResponse], error) {
	_, target, err := adminTarget(req, req.Msg.GetTargetUserId())
	if err != nil {
		return nil, err
	}
	operator, err := operatorOf(req)
	if err != nil {
		return nil, err
	}
	if err := a.accounts.GrantPermission(ctx, operator, target, req.Msg.GetPermission()); err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(&userv1.GrantPermissionResponse{}), nil
}

func (a *UserAPI) RevokePermission(ctx context.Context, req *connect.Request[userv1.RevokePermissionRequest]) (*connect.Response[userv1.RevokePermissionResponse], error) {
	caller, target, err := adminTarget(req, req.Msg.GetTargetUserId())
	if err != nil {
		return nil, err
	}
	if err := a.accounts.RevokePermission(ctx, caller, target, req.Msg.GetPermission()); err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(&userv1.RevokePermissionResponse{}), nil
}

func (a *UserAPI) BanUser(ctx context.Context, req *connect.Request[userv1.BanUserRequest]) (*connect.Response[userv1.BanUserResponse], error) {
	caller, target, err := adminTarget(req, req.Msg.GetTargetUserId())
	if err != nil {
		return nil, err
	}
	if err := a.accounts.SetStatus(ctx, caller, target, req.Msg.GetStatus()); err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(&userv1.BanUserResponse{}), nil
}

var accountFilters = map[userv1.AccountFilter]repository.AccountFilter{
	userv1.AccountFilter_ACCOUNT_FILTER_ALL:        repository.AccountsAll,
	userv1.AccountFilter_ACCOUNT_FILTER_PRIVILEGED: repository.AccountsPrivileged,
	userv1.AccountFilter_ACCOUNT_FILTER_BLOCKED:    repository.AccountsBlocked,
}

func (a *UserAPI) ListAccounts(ctx context.Context, req *connect.Request[userv1.ListAccountsRequest]) (*connect.Response[userv1.ListAccountsResponse], error) {
	caller, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	filter, ok := accountFilters[req.Msg.GetFilter()]
	if !ok {
		return nil, invalidArg(errors.New("不认识的账号筛选"))
	}
	page, err := a.accounts.ListAccounts(ctx, caller, filter, req.Msg.GetPage())
	if err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(accountPageToProto(page)), nil
}

func (a *UserAPI) GetAccount(ctx context.Context, req *connect.Request[userv1.GetAccountRequest]) (*connect.Response[userv1.GetAccountResponse], error) {
	caller, target, err := adminTarget(req, req.Msg.GetUserId())
	if err != nil {
		return nil, err
	}
	detail, err := a.accounts.GetAccount(ctx, caller, target, extractSessionID(req))
	if err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(accountDetailToProto(detail, a.accounts.AccessMinutes())), nil
}

func (a *UserAPI) FindAccount(ctx context.Context, req *connect.Request[userv1.FindAccountRequest]) (*connect.Response[userv1.FindAccountResponse], error) {
	caller, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	id, err := a.accounts.FindAccount(ctx, caller, req.Msg.GetName())
	if err != nil {
		return nil, accountError(ctx, err)
	}
	out := &userv1.FindAccountResponse{}
	if !id.IsZero() {
		out.UserId = id.String()
	}
	return connect.NewResponse(out), nil
}

// operatorOf 动手的管理员: 他自己与正在用的这条会话 (看他最近认证过没有)。
func operatorOf(req connect.AnyRequest) (service.Operator, error) {
	caller, err := extractUserID(req)
	return service.Operator{ID: caller, SessionID: extractSessionID(req)}, err
}

// setupFailure 建号与发设定码没成功: 「不是管理员」「这个账号不能动」与别的后台操作同一种回答, 其余是内核裁决的, 带 AccountFailure。
func setupFailure(ctx context.Context, err error) error {
	rpcerror.Helper()
	if errors.As(err, new(*service.ProtectedError)) || errors.Is(err, service.ErrNotAdmin) {
		return accountError(ctx, err)
	}
	return accountFailure(ctx, err, flowAdmin)
}

func (a *UserAPI) CreateAccount(ctx context.Context, req *connect.Request[userv1.CreateAccountRequest]) (*connect.Response[userv1.CreateAccountResponse], error) {
	operator, err := operatorOf(req)
	if err != nil {
		return nil, err
	}
	created, err := a.accounts.CreateAccount(ctx, operator, service.NewAccount{
		Username: req.Msg.GetUsername(), Name: req.Msg.GetName(), Email: req.Msg.GetEmail(), EmailVerified: req.Msg.GetEmailVerified(),
	})
	if err != nil {
		return nil, setupFailure(ctx, err)
	}
	return connect.NewResponse(&userv1.CreateAccountResponse{Account: briefToProto(created.Account), SetupCode: setupCodeToProto(created.SetupCode)}), nil
}

func (a *UserAPI) IssueSetupCode(ctx context.Context, req *connect.Request[userv1.IssueSetupCodeRequest]) (*connect.Response[userv1.IssueSetupCodeResponse], error) {
	_, target, err := adminTarget(req, req.Msg.GetUserId())
	if err != nil {
		return nil, err
	}
	operator, err := operatorOf(req)
	if err != nil {
		return nil, err
	}
	issued, err := a.accounts.IssueSetupCode(ctx, operator, target, req.Msg.GetSuspectedCompromise())
	if err != nil {
		return nil, setupFailure(ctx, err)
	}
	out := &userv1.IssueSetupCodeResponse{SetupCode: setupCodeToProto(&issued.SetupCode)}
	if r := issued.Revoked; r != nil {
		out.Revoked = &userv1.RevokeAccountDevicesResponse{Revoked: r.Count, AtOnce: r.AtOnce, AccessMinutes: a.accounts.AccessMinutes()}
	}
	return connect.NewResponse(out), nil
}

func (a *UserAPI) RevokeAccountDevice(ctx context.Context, req *connect.Request[userv1.RevokeAccountDeviceRequest]) (*connect.Response[userv1.RevokeAccountDeviceResponse], error) {
	caller, target, err := adminTarget(req, req.Msg.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := a.accounts.RevokeDevice(ctx, caller, target, req.Msg.GetSessionId(), extractSessionID(req)); err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(&userv1.RevokeAccountDeviceResponse{AccessMinutes: a.accounts.AccessMinutes()}), nil
}

func (a *UserAPI) RevokeAccountDevices(ctx context.Context, req *connect.Request[userv1.RevokeAccountDevicesRequest]) (*connect.Response[userv1.RevokeAccountDevicesResponse], error) {
	caller, target, err := adminTarget(req, req.Msg.GetUserId())
	if err != nil {
		return nil, err
	}
	out, err := a.accounts.RevokeDevices(ctx, caller, target)
	if err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(&userv1.RevokeAccountDevicesResponse{Revoked: out.Count, AtOnce: out.AtOnce, AccessMinutes: a.accounts.AccessMinutes()}), nil
}

var loginStatuses = map[userv1.LoginResult]string{
	userv1.LoginResult_LOGIN_RESULT_UNSPECIFIED: "",
	userv1.LoginResult_LOGIN_RESULT_SUCCEEDED:   model.LoginStatusSuccess,
	userv1.LoginResult_LOGIN_RESULT_FAILED:      model.LoginStatusFailed,
}

func (a *UserAPI) ListLoginAttempts(ctx context.Context, req *connect.Request[userv1.ListLoginAttemptsRequest]) (*connect.Response[userv1.ListLoginAttemptsResponse], error) {
	caller, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	var filter repository.LoginFilter
	status, ok := loginStatuses[req.Msg.GetResult()]
	if !ok {
		return nil, invalidArg(errors.New("不认识的登录结果"))
	}
	filter.Status = status
	if raw := req.Msg.GetUserId(); raw != "" {
		if _, filter.UserID, err = adminTarget(req, raw); err != nil {
			return nil, err
		}
	}
	page, err := a.accounts.ListLoginAttempts(ctx, caller, filter, req.Msg.GetPage())
	if err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(loginAttemptPageToProto(page)), nil
}

// GetMailReport 近几天寄出几封、没寄出几封。
func (a *UserAPI) GetMailReport(ctx context.Context, req *connect.Request[userv1.GetMailReportRequest]) (*connect.Response[userv1.GetMailReportResponse], error) {
	caller, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	report, err := a.mail.Report(ctx, caller)
	if err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(mailReportToProto(report)), nil
}

func (a *UserAPI) ListLockouts(ctx context.Context, req *connect.Request[userv1.ListLockoutsRequest]) (*connect.Response[userv1.ListLockoutsResponse], error) {
	caller, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	lockouts, err := a.accounts.ListLockouts(ctx, caller)
	if err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(lockoutsToProto(lockouts)), nil
}

func (a *UserAPI) ReleaseLockout(ctx context.Context, req *connect.Request[userv1.ReleaseLockoutRequest]) (*connect.Response[userv1.ReleaseLockoutResponse], error) {
	caller, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	var released bool
	switch target := req.Msg.GetTarget().(type) {
	case *userv1.ReleaseLockoutRequest_UserId:
		_, id, parseErr := adminTarget(req, target.UserId)
		if parseErr != nil {
			return nil, parseErr
		}
		released, err = a.accounts.ReleaseAccountLockout(ctx, caller, id)
	case *userv1.ReleaseLockoutRequest_Ip:
		if _, parseErr := netip.ParseAddr(target.Ip); parseErr != nil {
			return nil, invalidArg(fmt.Errorf("不是合法的 IP 地址: %s", target.Ip))
		}
		released, err = a.accounts.ReleaseAddressLockout(ctx, caller, target.Ip)
	default:
		return nil, invalidArg(errors.New("没有说要解开哪一个"))
	}
	if err != nil {
		return nil, accountError(ctx, err)
	}
	return connect.NewResponse(&userv1.ReleaseLockoutResponse{Released: released}), nil
}
