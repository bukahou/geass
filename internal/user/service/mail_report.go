package service

import (
	"context"
	"errors"
	"time"

	"github.com/bukahou/geass/internal/user/mailer"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/cache"
)

const (
	// MailReportWindow 发信的数看近几天。寄信记录至少要留这么久 (配置里核对)
	MailReportWindow = 7 * 24 * time.Hour
	// recentFailedLetters 没寄出的列最近几条
	recentFailedLetters = 5
)

// MailReport 近几天寄出几封、没寄出几封。「寄出」= 发信服务器收下了, 不等于对方收到。
type MailReport struct {
	// Enabled false = 这个环境不发信, 其余都是零值
	Enabled      bool
	Sent, Failed int64
	// LastSentAt 最近寄出的一封, 不限近几天; 零值 = 保留着的记录里没有
	LastSentAt     time.Time
	RecentFailures []UndeliveredLetter // 新的在前
	GeneratedAt    time.Time
}

// UndeliveredLetter 一封没寄出的信。两个名字都可以直接显示。
type UndeliveredLetter struct {
	At             time.Time
	Letter, Reason string
}

// MailReporter 后台看发信好不好。
type MailReporter struct {
	*permissionCache
	deliveries *repository.MailDeliveryRepository
	enabled    bool
}

// NewMailReporter 构造。enabled 这个环境真的发信。
func NewMailReporter(deliveries *repository.MailDeliveryRepository, perms repository.PermissionRepository, permCache cache.Cache, enabled bool) (*MailReporter, error) {
	if deliveries == nil || perms == nil {
		return nil, errors.New("发信的报告缺少寄信记录或权限仓储")
	}
	return &MailReporter{permissionCache: &permissionCache{repo: perms, cache: permCache}, deliveries: deliveries, enabled: enabled}, nil
}

// Report 见 MailReport。只有管理员能看。
func (r *MailReporter) Report(ctx context.Context, caller binuuid.ID) (MailReport, error) {
	if err := r.requireAdmin(ctx, caller); err != nil {
		return MailReport{}, err
	}
	now := time.Now()
	out := MailReport{Enabled: r.enabled, GeneratedAt: now}
	if !r.enabled {
		return out, nil
	}
	since := now.Add(-MailReportWindow)
	var err error
	if out.Sent, out.Failed, err = r.deliveries.CountSince(ctx, since); err != nil {
		return MailReport{}, err
	}
	if at, found, err := r.deliveries.LastSent(ctx); err != nil {
		return MailReport{}, err
	} else if found {
		out.LastSentAt = at
	}
	failures, err := r.deliveries.RecentFailures(ctx, since, recentFailedLetters)
	if err != nil {
		return MailReport{}, err
	}
	for _, f := range failures {
		out.RecentFailures = append(out.RecentFailures, UndeliveredLetter{At: f.SentAt, Letter: mailer.LetterName(f.Kind), Reason: mailer.FailureReason(*f.Failure).Name()})
	}
	return out, nil
}
