package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/pkg/binuuid"
	"github.com/bukahou/geass-v3/pkg/localauth"
)

// NewCredentialStore 返回 localauth.CredentialStore 的落库实现。
//
// ⚠️ 本文件是模块与宿主的【适配层】: 模块用 string 表达 userID
// (它不假设宿主的 id 形态), 而 geass 用 UUID/BINARY(16)。
// 转换只发生在这里, ⛔ 不让 binuuid 泄进模块。
func NewCredentialStore(db *gorm.DB) localauth.CredentialStore {
	return &credentialStore{db: db}
}

type credentialStore struct {
	db *gorm.DB
}

func (s *credentialStore) LoadCredential(
	ctx context.Context, userID string,
) (localauth.Credential, bool, error) {
	uid, err := binuuid.Parse(userID)
	if err != nil {
		return localauth.Credential{}, false, fmt.Errorf("user_id 不是合法 UUID: %w", err)
	}
	var row model.User
	err = s.db.WithContext(ctx).Where("id = ?", uid).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return localauth.Credential{}, false, nil
	}
	if err != nil {
		return localauth.Credential{}, false, fmt.Errorf("读取用户失败: %w", err)
	}
	return localauth.Credential{
		// ⭐ 纯 OIDC 账号的 PasswordHash 是 NULL → 空串,
		// 而空串在模块里正是"可以设初始口令"的判据。
		Hash: row.HashOrEmpty(),
		// ⚠️ 用 CanLogin 白名单, ⛔ 不是 `!= StatusBanned` ——
		// 2026-09-05 的黑名单缺陷就是那样让停用账号照常登录的。
		Active: row.Status.CanLogin(),
	}, true, nil
}

// SaveCredential 写入新口令。
//
// # ⚠️⚠️ hash 与 changedAt 必须在【同一条 UPDATE】里
//
// ⛔ 分两步写是一个静默的安全缺口: 若第二步失败, 口令变了而时间戳没变,
// 于是 §7.7 的"改密即失效"判据永远不成立 —— 所有旧会话【永久有效】,
// 且没有任何症状(改密成功了, 用户满意, 攻击者的会话也还在)。
//
// ⚠️ 列名走 model 的常量。2026-09-05 的四处事故全部源于硬写字符串列名,
// 而 repository 包的 schema 一致性测试会核对这些常量真实存在。
func (s *credentialStore) SaveCredential(
	ctx context.Context, userID, hash string, changedAt time.Time,
) error {
	uid, err := binuuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("user_id 不是合法 UUID: %w", err)
	}
	res := s.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", uid).
		Updates(map[string]any{
			model.ColUserPasswordHash:      hash,
			model.ColUserPasswordChangedAt: changedAt,
		})
	if res.Error != nil {
		return fmt.Errorf("保存新口令失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		// ⚠️ 没有匹配的行 —— 用户在流程中途被删了。
		// ⛔ 不能当成功: 调用方会据此吊销会话并重签, 而口令根本没写进去。
		return fmt.Errorf("保存新口令失败: 用户 %s 不存在", userID)
	}
	return nil
}
