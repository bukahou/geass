// admin_service.go: 管理端操作 (用户列表 / 封禁)。
//
// 共用的 requireAdmin 在 user_service.go —— 权限管理等非 admin 文件也用它。
package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/internal/user/model"
)

// ============ admin ============

func (s *userService) ListUsers(ctx context.Context, callerUserID binuuid.ID, page, pageSize int, statusFilter string) (*UserPage, error) {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return nil, err
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	// 单页上限: 人员管理按页取 (前端每页 50); 更大的请求按上限取, 不报错
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize

	items, total, err := s.userRepo.ListAll(ctx, offset, pageSize, statusFilter)
	if err != nil {
		return nil, err
	}

	return &UserPage{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *userService) BanUser(ctx context.Context, callerUserID, targetUserID binuuid.ID, status string) error {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return err
	}

	st, ok := model.ParseStatus(status)
	if !ok {
		return ErrInvalidStatus
	}

	target, err := s.userRepo.GetByID(ctx, targetUserID)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrUserNotFound
	}

	if err := s.userRepo.UpdateStatus(ctx, targetUserID, st); err != nil {
		return err
	}
	// 审计: 谁把谁改成了什么状态 (访问日志只有路径与调用者, 看不出封禁还是解封、对象是谁)
	slog.InfoContext(ctx, "审计: 修改用户状态",
		"event", "user.status_changed", "operator_id", callerUserID.String(), "target_id", targetUserID.String(),
		"from", target.Status.String(), "to", st.String())

	// ⭐ 改成【任何不能登录的状态】都同步吊销全部会话 ——
	// ⛔ 不是只在 banned 时。
	//
	// ⚠️ 用与登录路径【同一个判据】(CanLogin 白名单)。写成 `== StatusBanned`
	// 会让"停用"变成一个半截的状态: 登录被拒了, 但已有的会话还活着,
	// 于是被停用的人靠手里的 refresh 可以一直续下去 —— 停用等于没停。
	if !st.CanLogin() {
		// ⚠️ 失败不中断封禁 —— 状态已改, refresh 时也会按 CanLogin 拦下; 但必须留痕
		if err := s.sessionRepo.RevokeAllByUserID(ctx, targetUserID); err != nil {
			slog.WarnContext(ctx, "封禁时吊销已有会话失败, 已有会话要到下次 refresh 才被拦下",
				"user_id", targetUserID.String(), "status", status, "err", err)
		}

		// ⭐ 同时推进吊销纪元 —— 让【已签发的 access token】立即失效。
		//
		// ⚠️ 没有这一步, 封禁只对 refresh 侧立即生效: 被封的人手里那张
		// access token 仍能用满 TTL(默认 900 秒)。⛔ 而"封禁"这个动作
		// 的语义就是"现在就把他挡在外面", 15 分钟的延迟不符合它。
		//
		// ⚠️ 失败不中断封禁 —— 会话已经吊销了, §7.7 也会在下次 refresh
		// 时拦住, 只是少了"立刻"这一层。但必须留痕。
		if s.revocation != nil {
			if err := s.revocation.RevokeIssuedThrough(ctx, targetUserID.String(), time.Now()); err != nil {
				slog.WarnContext(ctx, "封禁时推进吊销纪元失败, access token 将延迟到过期后才失效",
					"event", string(localauth.EventRevocationWriteFailed),
					"user_id", targetUserID.String(), "err", err)
			}
		}
	}
	return nil
}
