package api

import (
	"strconv"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/internal/user/service"
)

func briefToProto(b repository.AccountBrief) *userv1.AccountBrief {
	return &userv1.AccountBrief{Id: b.ID.String(), Username: b.Username, Name: b.Name, AvatarUrl: b.AvatarURL}
}

func accountToProto(a service.Account) *userv1.Account {
	return &userv1.Account{
		Profile: briefToProto(a.AccountBrief), Self: a.Self, Permissions: a.Permissions,
		HasPassword: a.Kind == model.KindLocal, HasThirdParty: a.Kind == model.KindThirdParty, Devices: a.Devices, Status: a.Status.String(),
		LastLoginAt: timestampPtrOrNil(a.LastLoginAt), CreatedAt: timestampOrNil(a.CreatedAt),
		PasswordSet: a.PasswordSet, CanIssueSetupCode: a.SetupCodeNote == "", SetupCodeNote: a.SetupCodeNote,
		ProviderName: a.ProviderName,
	}
}

func accountPageToProto(p service.AccountPage) *userv1.ListAccountsResponse {
	out := &userv1.ListAccountsResponse{
		Counts: &userv1.AccountCounts{All: p.Counts.All, Privileged: p.Counts.Privileged, Blocked: p.Counts.Blocked},
		Total:  p.Total, PageSize: service.AccountPageSize, PageCount: p.PageCount, GeneratedAt: timestamppb.Now(),
	}
	for _, a := range p.Accounts {
		out.Accounts = append(out.Accounts, accountToProto(a))
	}
	return out
}

var statusActions = map[service.StatusAction]userv1.StatusAction{
	service.StatusFixed: userv1.StatusAction_STATUS_ACTION_UNSPECIFIED,
	service.StatusBan:   userv1.StatusAction_STATUS_ACTION_BAN,
	service.StatusUnban: userv1.StatusAction_STATUS_ACTION_UNBAN,
}

func accountDetailToProto(d service.AccountDetail, accessMinutes int32) *userv1.GetAccountResponse {
	out := &userv1.GetAccountResponse{
		Account: accountToProto(d.Account), ProtectedNote: d.ProtectedNote, StatusAction: statusActions[d.StatusAction],
		CanRevokeAll: d.CanRevokeAll, AccessMinutes: accessMinutes, RevokesAtOnce: d.RevokesAtOnce, GeneratedAt: timestamppb.Now(),
	}
	for _, p := range d.Switches {
		out.Switches = append(out.Switches, &userv1.PermissionSwitch{
			Permission: p.Permission, Label: p.Label, Description: p.Description, Granted: p.Granted, Editable: p.Editable,
		})
	}
	for _, r := range d.DeviceList {
		id, _ := strconv.ParseInt(r.ID, 10, 64) // 编号来自本服务自己的表, 一定是数字
		out.Devices = append(out.Devices, &userv1.AccountDevice{
			SessionId: id, Name: r.DeviceInfo, LastActiveAt: timestampOrNil(r.LastActiveAt), CreatedAt: timestampOrNil(r.CreatedAt),
			Current: r.ID == d.CurrentDevice,
		})
	}
	return out
}

func loginAttemptPageToProto(p service.LoginAttemptPage) *userv1.ListLoginAttemptsResponse {
	out := &userv1.ListLoginAttemptsResponse{
		Counts: &userv1.LoginCounts{All: p.Counts.Succeeded + p.Counts.Failed, Succeeded: p.Counts.Succeeded, Failed: p.Counts.Failed},
		Total:  p.Total, PageSize: service.LoginPageSize, PageCount: p.PageCount, DeviceDays: p.DeviceDays, RetentionDays: p.KeptDays, GeneratedAt: timestamppb.Now(),
	}
	for _, a := range p.Attempts {
		attempt := &userv1.LoginAttempt{
			Id: a.ID, Succeeded: a.LoginStatus == model.LoginStatusSuccess, Reason: a.FailureReason,
			Device: a.DeviceInfo, Ip: a.IPAddress, At: timestampOrNil(a.LoginTime),
		}
		if a.Account != nil {
			attempt.Account = briefToProto(*a.Account)
		}
		out.Attempts = append(out.Attempts, attempt)
	}
	for _, d := range p.Devices {
		out.Devices = append(out.Devices, &userv1.DeviceCount{Name: d.Name, Count: d.Count})
	}
	for _, a := range p.Accounts {
		out.Accounts = append(out.Accounts, briefToProto(a))
	}
	return out
}

func setupCodeToProto(c *service.SetupCode) *userv1.SetupCode {
	if c == nil {
		return nil
	}
	return &userv1.SetupCode{Username: c.Username, Code: c.Code, ExpiresAt: timestampOrNil(c.ExpiresAt)}
}

func mailReportToProto(r service.MailReport) *userv1.GetMailReportResponse {
	out := &userv1.GetMailReportResponse{
		Enabled: r.Enabled, WindowDays: int32(service.MailReportWindow / (24 * time.Hour)), Sent: r.Sent, Failed: r.Failed,
		LastSentAt: timestampOrNil(r.LastSentAt), GeneratedAt: timestampOrNil(r.GeneratedAt),
	}
	for _, f := range r.RecentFailures {
		out.RecentFailures = append(out.RecentFailures, &userv1.UndeliveredLetter{At: timestampOrNil(f.At), Letter: f.Letter, Reason: f.Reason})
	}
	return out
}

func lockoutsToProto(l service.Lockouts) *userv1.ListLockoutsResponse {
	out := &userv1.ListLockoutsResponse{UnknownNames: l.UnknownNames}
	for _, a := range l.Accounts {
		out.Accounts = append(out.Accounts, &userv1.AccountLockout{
			Account: briefToProto(a.Account), Failures: int32(a.Failures),
			LastFailedAt: timestampOrNil(a.LastFailedAt), ReleasedAt: timestampOrNil(a.ReleasedAt),
		})
	}
	for _, a := range l.Addresses {
		out.Addresses = append(out.Addresses, &userv1.AddressLockout{
			Ip: a.Address, Failures: int32(a.Failures), LastFailedAt: timestampOrNil(a.LastFailedAt), ReleasedAt: timestampOrNil(a.ReleasedAt),
		})
	}
	return out
}
