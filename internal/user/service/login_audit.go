package service

import (
	"context"
	"time"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

const (
	LoginPageSize     = 25  // 登录记录每页几条
	loginDeviceDays   = 30  // 「用什么设备登录」按近几天算
	loginDevicesShown = 8   // 最多列几种设备
	loginAccountsMax  = 200 // 筛选里最多列几个账号
)

// LoginAttemptPage 后台登录记录页。只有账号存在的登录 (用户名写错的不入库), 只留最近 KeptDays 天。
type LoginAttemptPage struct {
	Attempts   []repository.LoginAttemptRow
	Counts     repository.LoginCounts // 按账号筛过, 没按结果筛
	Total      int64
	PageCount  int32
	Devices    []repository.DeviceCount // 近 DeviceDays 天登录成功的; 不随筛选变
	DeviceDays int32
	KeptDays   int32
	Accounts   []repository.AccountBrief
}

func (s *accountAdmin) ListLoginAttempts(ctx context.Context, caller binuuid.ID, filter repository.LoginFilter, page int32) (LoginAttemptPage, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return LoginAttemptPage{}, err
	}
	out := LoginAttemptPage{DeviceDays: loginDeviceDays, KeptDays: int32(s.cfg.LoginsKeptFor / (24 * time.Hour))}
	var err error
	if out.Counts, err = s.cfg.Repo.CountLoginAttempts(ctx, filter.UserID); err != nil {
		return LoginAttemptPage{}, err
	}
	switch filter.Status {
	case model.LoginStatusSuccess:
		out.Total = out.Counts.Succeeded
	case model.LoginStatusFailed:
		out.Total = out.Counts.Failed
	default:
		out.Total = out.Counts.Succeeded + out.Counts.Failed
	}
	out.PageCount = pageCount(out.Total, LoginPageSize)
	if out.Attempts, err = s.cfg.Repo.ListLoginAttempts(ctx, filter, pageOf(page, LoginPageSize), LoginPageSize); err != nil {
		return LoginAttemptPage{}, err
	}
	if out.Devices, err = s.cfg.Repo.CountLoginDevices(ctx, s.now().AddDate(0, 0, -loginDeviceDays), loginDevicesShown); err != nil {
		return LoginAttemptPage{}, err
	}
	if out.Accounts, err = s.cfg.Repo.ListLoginAccounts(ctx, loginAccountsMax); err != nil {
		return LoginAttemptPage{}, err
	}
	return out, nil
}

// loginRefusedReason 密码对、但账号状态不允许登录时, 登录记录里写的原因。
func loginRefusedReason(status model.Status) string {
	if status == model.StatusBanned {
		return "账号已被封禁"
	}
	return "账号已停用"
}
