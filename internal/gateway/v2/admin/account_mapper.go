package admin

import (
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"github.com/bukahou/geass/pkg/permission"
)

// optUUID 空串 (没有这个人) 给 nil。
func optUUID(s string) *openapi_types.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &id
}

func toAccount(a *userv1.Account, w *adminv1.AccountWatching) api.AdminAccount {
	out := api.AdminAccount{
		Id: parseUUID(a.GetProfile().GetId()), Username: a.GetProfile().GetUsername(), Name: a.GetProfile().GetName(), AvatarUrl: shared.OptStr(a.GetProfile().GetAvatarUrl()),
		Self: a.GetSelf(), Permissions: make([]api.AdminHeldPermission, 0, len(a.GetPermissions())),
		HasPassword: a.GetHasPassword(), HasThirdParty: a.GetHasThirdParty(), Devices: a.GetDevices(),
		PasswordSet: a.GetPasswordSet(), CanIssueSetupCode: a.GetCanIssueSetupCode(), SetupCodeNote: shared.OptStr(a.GetSetupCodeNote()),
		ProviderName: shared.OptStr(a.GetProviderName()),
		Status:       api.UserStatus(a.GetStatus()), LastLoginAt: timePtr(a.GetLastLoginAt()),
		WatchedSeconds: w.GetSeconds(), LastWatchedAt: timePtr(w.GetLastWatchedAt()),
	}
	for _, p := range a.GetPermissions() {
		out.Permissions = append(out.Permissions, api.AdminHeldPermission{Key: api.PermissionKey(p), Label: permission.Label(p)})
	}
	return out
}

func toAccountPage(filter api.AdminAccountFilter, page int32, m *userv1.ListAccountsResponse, w *adminv1.ListAccountWatchingResponse) api.AdminAccountPage {
	watching := make(map[string]*adminv1.AccountWatching, len(w.GetAccounts()))
	for _, a := range w.GetAccounts() {
		watching[a.GetUserId()] = a
	}
	out := api.AdminAccountPage{
		GeneratedAt: m.GetGeneratedAt().AsTime(), Filter: filter,
		Counts:        api.AdminAccountCounts{All: m.GetCounts().GetAll(), Privileged: m.GetCounts().GetPrivileged(), Blocked: m.GetCounts().GetBlocked()},
		RecentViewers: w.GetRecentViewers(), RecentDays: w.GetRecentDays(),
		Total: m.GetTotal(), Page: page, PageSize: m.GetPageSize(), PageCount: m.GetPageCount(),
		Items: make([]api.AdminAccount, 0, len(m.GetAccounts())),
	}
	for _, a := range m.GetAccounts() {
		out.Items = append(out.Items, toAccount(a, watching[a.GetProfile().GetId()]))
	}
	return out
}

var statusActions = map[userv1.StatusAction]api.AdminStatusAction{
	userv1.StatusAction_STATUS_ACTION_UNSPECIFIED: api.AdminStatusActionNone,
	userv1.StatusAction_STATUS_ACTION_BAN:         api.AdminStatusActionBan,
	userv1.StatusAction_STATUS_ACTION_UNBAN:       api.AdminStatusActionUnban,
}

func toAccountDetail(m *userv1.GetAccountResponse, w *adminv1.GetAccountActivityResponse) api.AdminAccountDetail {
	out := api.AdminAccountDetail{
		GeneratedAt: m.GetGeneratedAt().AsTime(), Account: toAccount(m.GetAccount(), w.GetWatching()), CreatedAt: m.GetAccount().GetCreatedAt().AsTime(),
		WatchedWorks: w.GetWatchedWorks(), Favorites: w.GetFavorites(),
		Permissions:   make([]api.AdminPermissionSwitch, 0, len(m.GetSwitches())),
		ProtectedNote: shared.OptStr(m.GetProtectedNote()), StatusAction: statusActions[m.GetStatusAction()],
		Devices: make([]api.AdminDevice, 0, len(m.GetDevices())), CanRevokeAll: m.GetCanRevokeAll(),
		AccessMinutes: m.GetAccessMinutes(), RevokesAtOnce: m.GetRevokesAtOnce(),
		RecentWatches: toWatchedWorks(w.GetRecentWatches()), RecentDays: w.GetRecentDays(),
	}
	for _, p := range m.GetSwitches() {
		out.Permissions = append(out.Permissions, api.AdminPermissionSwitch{
			Key: api.PermissionKey(p.GetPermission()), Label: p.GetLabel(), Description: p.GetDescription(), Granted: p.GetGranted(), Editable: p.GetEditable(),
		})
	}
	for _, d := range m.GetDevices() {
		out.Devices = append(out.Devices, api.AdminDevice{
			SessionId: d.GetSessionId(), Name: d.GetName(), LastActiveAt: d.GetLastActiveAt().AsTime(), CreatedAt: d.GetCreatedAt().AsTime(), Current: d.GetCurrent(),
		})
	}
	return out
}

func toSetupCode(c *userv1.SetupCode) *api.AdminSetupCode {
	if c == nil {
		return nil
	}
	return &api.AdminSetupCode{Username: c.GetUsername(), Code: c.GetCode(), ExpiresAt: c.GetExpiresAt().AsTime()}
}

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toAccountBrief(b *userv1.AccountBrief) api.AdminAccountBrief {
	return api.AdminAccountBrief{Id: parseUUID(b.GetId()), Username: b.GetUsername(), Name: b.GetName(), AvatarUrl: shared.OptStr(b.GetAvatarUrl())}
}

func toLoginPage(page int32, m *userv1.ListLoginAttemptsResponse, l *userv1.ListLockoutsResponse) api.AdminLoginPage {
	out := api.AdminLoginPage{
		GeneratedAt: m.GetGeneratedAt().AsTime(),
		Counts:      api.AdminLoginCounts{All: m.GetCounts().GetAll(), Succeeded: m.GetCounts().GetSucceeded(), Failed: m.GetCounts().GetFailed()},
		Total:       m.GetTotal(), Page: page, PageSize: m.GetPageSize(), PageCount: m.GetPageCount(),
		Items:   make([]api.AdminLoginAttempt, 0, len(m.GetAttempts())),
		Devices: make([]api.AdminLoginDevice, 0, len(m.GetDevices())), DeviceDays: m.GetDeviceDays(), RetentionDays: m.GetRetentionDays(),
		Accounts: make([]api.AdminAccountBrief, 0, len(m.GetAccounts())), Lockouts: toLockouts(l),
	}
	for _, a := range m.GetAttempts() {
		item := api.AdminLoginAttempt{
			Id: a.GetId(), Succeeded: a.GetSucceeded(), Reason: a.GetReason(), Device: a.GetDevice(), Ip: a.GetIp(), At: a.GetAt().AsTime(),
		}
		if a.GetAccount() != nil {
			brief := toAccountBrief(a.GetAccount())
			item.Account = &brief
		}
		out.Items = append(out.Items, item)
	}
	for _, d := range m.GetDevices() {
		out.Devices = append(out.Devices, api.AdminLoginDevice{Name: d.GetName(), Count: d.GetCount()})
	}
	for _, a := range m.GetAccounts() {
		out.Accounts = append(out.Accounts, toAccountBrief(a))
	}
	return out
}

func toLockouts(l *userv1.ListLockoutsResponse) api.AdminLockouts {
	out := api.AdminLockouts{
		Accounts: make([]api.AdminAccountLockout, 0, len(l.GetAccounts())), Addresses: make([]api.AdminAddressLockout, 0, len(l.GetAddresses())),
		UnknownNames: l.GetUnknownNames(),
	}
	for _, a := range l.GetAccounts() {
		out.Accounts = append(out.Accounts, api.AdminAccountLockout{
			Account: toAccountBrief(a.GetAccount()), Failures: a.GetFailures(), LastFailedAt: a.GetLastFailedAt().AsTime(), ReleasedAt: timePtr(a.GetReleasedAt()),
		})
	}
	for _, a := range l.GetAddresses() {
		out.Addresses = append(out.Addresses, api.AdminAddressLockout{
			Ip: a.GetIp(), Failures: a.GetFailures(), LastFailedAt: a.GetLastFailedAt().AsTime(), ReleasedAt: timePtr(a.GetReleasedAt()),
		})
	}
	return out
}
