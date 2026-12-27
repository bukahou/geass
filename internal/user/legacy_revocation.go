package user

import (
	"context"
	"log/slog"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/gokit/localauth"
)

// legacyRevocation 把吊销纪元存储接给 gokit 的守卫用 (它们认的是另一个接口); epochs 为 nil = 没启用。
func legacyRevocation(epochs localaccount.EpochStore) *localauth.RevocationChecker {
	var store localauth.RevocationStore
	if epochs != nil {
		store = legacyEpochStore{epochs}
	}
	return localauth.NewRevocationChecker(store,
		localauth.WithRevocationAudit(func(ctx context.Context, e localauth.AuditEvent) {
			slog.WarnContext(ctx, "吊销纪元查询不可用", "event", string(e.Kind), "user_id", e.UserID, "detail", e.Detail)
		}))
}

type legacyEpochStore struct{ localaccount.EpochStore }

// SaveEpoch 往下取整到秒: gokit 的守卫按「不足一秒的舍掉」算时刻, 新的存储是往上进的 ——
// 不先取整, 改密那一秒里给当前设备重签的令牌就会被一起吊销掉。
func (s legacyEpochStore) SaveEpoch(ctx context.Context, userID string, epoch time.Time) error {
	return s.AdvanceEpoch(ctx, userID, epoch.Truncate(time.Second))
}
