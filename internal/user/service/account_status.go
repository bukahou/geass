package service

import (
	"context"
	"errors"
	"time"

	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// NewAccountStatusFunc 是会话守卫「轮换之后复查账号状态」用的查询: 按 user_id 读用户,
// 给出能否续期与改密时间。
//
// ⚠️ 能否续期的判据是 model.Status.CanLogin —— 与登录、续期预查同一个。
// 三处不一致时, 预查放行的账号会在轮换之后才被拒 (或反过来)。
//
// ⚠️ 查不到用户返回 Active=false 而【不是】错误: 报错会走「存储故障」分支 (5xx),
// 而用户不存在时会话当然失效, 是一次正常的 401。
func NewAccountStatusFunc(users repository.UserRepository) localauth.AccountStatusFunc {
	return func(ctx context.Context, userID string) (localauth.AccountStatus, error) {
		uid, err := binuuid.Parse(userID)
		if err != nil {
			return localauth.AccountStatus{}, err
		}
		u, err := users.GetByID(ctx, uid)
		if errors.Is(err, ErrUserNotFound) {
			return localauth.AccountStatus{Active: false}, nil
		}
		if err != nil {
			return localauth.AccountStatus{}, err
		}
		var changedAt time.Time
		if u.PasswordChangedAt != nil {
			changedAt = *u.PasswordChangedAt
		}
		return localauth.AccountStatus{
			Active:            u.Status.CanLogin(),
			PasswordChangedAt: changedAt,
		}, nil
	}
}
