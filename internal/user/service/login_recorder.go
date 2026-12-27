package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// LoginRecorder 写登录记录 (user_logins, 本人与后台都看得到)。写不进只丢那一条, 不影响登录, 但要留痕。
// 用户名对不上账号的不记: 表里每一行都要有账号, 而那个「用户名」常常是误填的口令。
type LoginRecorder struct {
	logins repository.LoginRepository
	users  repository.UserRepository

	slots   chan struct{}
	pending sync.WaitGroup
}

const (
	// maxPendingRecords 同时在后台写的失败记录最多几条; 满了的丢掉并留痕, 不让登录等。
	maxPendingRecords = 64
	recordTimeout     = 5 * time.Second
)

// NewLoginRecorder 构造。
func NewLoginRecorder(logins repository.LoginRepository, users repository.UserRepository) *LoginRecorder {
	return &LoginRecorder{logins: logins, users: users, slots: make(chan struct{}, maxPendingRecords)}
}

// LoginFailure 登录没成功的原因。
type LoginFailure int

const (
	LoginWrongPassword LoginFailure = iota + 1
	LoginAccountUnusable
	LoginAccountLocked
	LoginSourceBlocked
)

// RecordSuccess 记一次成功的登录。
func (r *LoginRecorder) RecordSuccess(ctx context.Context, userID binuuid.ID) {
	r.insert(ctx, userID, model.LoginStatusSuccess, "")
}

// RecordFailure 记一次失败的登录, 在后台写: 账号存在才写这一条, 当场写的话, 「用户名存在」的回答就慢一截, 看得出来。
// userID 是空串 (对不上账号) 时什么都不做。
func (r *LoginRecorder) RecordFailure(ctx context.Context, userID string, failure LoginFailure) {
	id, err := binuuid.Parse(userID)
	if err != nil {
		return
	}
	select {
	case r.slots <- struct{}{}:
	default:
		slog.WarnContext(ctx, "同时要写的登录记录太多, 丢掉一条", "user_id", userID)
		return
	}
	detached := context.WithoutCancel(ctx) // 请求结束了也要写完
	r.pending.Go(func() {
		defer func() { <-r.slots }()
		writeCtx, cancel := context.WithTimeout(detached, recordTimeout)
		defer cancel()
		r.insert(writeCtx, id, model.LoginStatusFailed, r.reasonText(writeCtx, id, failure))
	})
}

// Wait 等后台的记录写完; ctx 先结束时不再等。停止接请求之后调。
func (r *LoginRecorder) Wait(ctx context.Context) {
	done := make(chan struct{})
	go func() { r.pending.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (r *LoginRecorder) insert(ctx context.Context, userID binuuid.ID, status, reason string) {
	origin := RequestOriginFrom(ctx)
	err := r.logins.Insert(ctx, &model.LoginRecord{
		UserID: userID, IPAddress: origin.Address, DeviceInfo: origin.deviceName(), LoginStatus: status, FailureReason: reason,
	})
	if err != nil {
		slog.WarnContext(ctx, "登录记录写入失败", "user_id", userID.String(), "login_status", status, "err", err)
	}
}

// reasonText 登录记录里显示的原因。
func (r *LoginRecorder) reasonText(ctx context.Context, userID binuuid.ID, failure LoginFailure) string {
	switch failure {
	case LoginWrongPassword:
		return "密码错误"
	case LoginAccountLocked:
		return "输错次数太多, 账号暂时锁定"
	case LoginSourceBlocked:
		return "这个来源输错次数太多, 暂时不让登录"
	default:
		user, err := r.users.GetByID(ctx, userID)
		if err != nil && !errors.Is(err, ErrUserNotFound) {
			slog.WarnContext(ctx, "写登录记录时读不到账号状态", "user_id", userID.String(), "err", err)
		}
		if user != nil && user.Status == model.StatusBanned {
			return "账号已被封禁"
		}
		return "账号已停用"
	}
}
