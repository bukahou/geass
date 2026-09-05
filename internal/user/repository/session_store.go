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

// NewSessionStore 返回 localauth.SessionStore 的落库实现。
//
// ⚠️ 本文件是模块与宿主的【适配层】：模块用 string 表达 userID
// （它不假设宿主的 id 形态），而 geass 用 UUID/BINARY(16)。
// 转换只发生在这里，⛔ 不让 binuuid 泄进模块。
func NewSessionStore(db *gorm.DB) localauth.SessionStore {
	return &sessionStore{db: db}
}

type sessionStore struct {
	db *gorm.DB
}

func (s *sessionStore) Create(ctx context.Context, rec localauth.SessionRecord, hash []byte) (localauth.SessionRecord, error) {
	uid, err := binuuid.Parse(rec.UserID)
	if err != nil {
		return localauth.SessionRecord{}, fmt.Errorf("会话的 user_id 不是合法 UUID: %w", err)
	}
	row := &model.Session{
		UserID:       uid,
		RefreshHash:  hash,
		DeviceInfo:   rec.DeviceInfo,
		IPAddress:    rec.ClientIP,
		ExpiresAt:    rec.ExpiresAt,
		CreatedAt:    rec.CreatedAt,
		LastActiveAt: rec.LastActiveAt,
		IsValid:      true,
	}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return localauth.SessionRecord{}, fmt.Errorf("建会话失败: %w", err)
	}
	// ⭐ GORM 把自增主键回填进 row.ID —— 调用方要用它做 sid claim。
	return toSessionRecord(*row), nil
}

// Rotate 用旧哈希换新哈希。
//
// ⭐ 核心是【单条 UPDATE + 受影响行数】：
//
//	UPDATE ... SET prev_refresh_hash = refresh_hash, refresh_hash = ?
//	WHERE refresh_hash = ? AND is_valid = 1 AND expires_at > NOW()
//
// ⛔ 绝不能写成「先 SELECT 查有没有，再 UPDATE」——
// 那是 TOCTOU：两个并发刷新都会查到有效，然后各自签出一个新 token，
// 于是一条会话分裂成两条，而重放检测从此对这条会话失去意义。
//
// ⚠️ 失配时【必须尽力填上 UserID】（按 prev_refresh_hash 反查），
// 否则守卫不知道该吊销谁 —— 见 localauth.SessionStore 的注释。
func (s *sessionStore) Rotate(
	ctx context.Context, oldHash, newHash []byte, newExpiry time.Time,
) (localauth.SessionRecord, bool, error) {
	res := s.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("refresh_hash = ? AND is_valid = 1 AND expires_at > ?", oldHash, time.Now()).
		Updates(map[string]any{
			// ⚠️ 用 gorm.Expr 引用列自身 —— 必须在同一条语句里完成
			// 「把当前哈希挪到 prev、写入新哈希」，⛔ 不能分两步。
			"prev_refresh_hash": gorm.Expr("refresh_hash"),
			"refresh_hash":      newHash,
			"expires_at":        newExpiry,
			"last_active_at":    time.Now(),
		})
	if res.Error != nil {
		return localauth.SessionRecord{}, false, fmt.Errorf("轮换会话失败: %w", res.Error)
	}

	if res.RowsAffected == 1 {
		var row model.Session
		if err := s.db.WithContext(ctx).
			Where("refresh_hash = ?", newHash).Take(&row).Error; err != nil {
			return localauth.SessionRecord{}, false, fmt.Errorf("读回轮换后的会话失败: %w", err)
		}
		return toSessionRecord(row), true, nil
	}

	// ⚠️ 没轮换到。⭐ 尽力找出这个哈希曾经属于谁 —— 那是重放检测能"反击"的依据。
	//
	// ⛔ 这里【不加 is_valid = 1】：一条已被吊销的会话，它的 prev 哈希
	// 同样能告诉我们归属，而"已吊销"恰恰是重放最可能命中的状态。
	var owner model.Session
	err := s.db.WithContext(ctx).
		Where("prev_refresh_hash = ? OR refresh_hash = ?", oldHash, oldHash).
		Take(&owner).Error
	if err == nil {
		return localauth.SessionRecord{UserID: owner.UserID.String()}, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return localauth.SessionRecord{}, false, fmt.Errorf("反查会话归属失败: %w", err)
	}
	// 完全找不到 —— 这个 token 从来不存在，或已被清理。⭐ 仍然返回"未轮换"，
	// 由守卫当作重放处理（只是没有可吊销的对象）。
	return localauth.SessionRecord{}, false, nil
}

func (s *sessionStore) FindByHash(ctx context.Context, hash []byte) (localauth.SessionRecord, bool, error) {
	var row model.Session
	err := s.db.WithContext(ctx).
		Where("refresh_hash = ? AND is_valid = 1 AND expires_at > ?", hash, time.Now()).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return localauth.SessionRecord{}, false, nil
	}
	if err != nil {
		return localauth.SessionRecord{}, false, fmt.Errorf("查询会话失败: %w", err)
	}
	return toSessionRecord(row), true, nil
}

// RevokeByHash 登出。⚠️ 找不到时返回 nil —— 登出是幂等的，
// 而且「这个 token 存不存在」本身就是不该泄漏的信息。
func (s *sessionStore) RevokeByHash(ctx context.Context, hash []byte) error {
	err := s.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("refresh_hash = ?", hash).
		Update("is_valid", false).Error
	if err != nil {
		return fmt.Errorf("吊销会话失败: %w", err)
	}
	return nil
}

// RevokeByID 吊销指定会话。
//
// ⚠️ user_id 必须一起匹配 —— ⛔ 只按 id 更新是一个 IDOR：
// 任何登录用户都能吊销任何人的会话。
func (s *sessionStore) RevokeByID(ctx context.Context, userID, sessionID string) error {
	uid, err := binuuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("user_id 不是合法 UUID: %w", err)
	}
	err = s.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND user_id = ?", sessionID, uid).
		Update("is_valid", false).Error
	if err != nil {
		return fmt.Errorf("吊销会话失败: %w", err)
	}
	return nil
}

func (s *sessionStore) RevokeAllByUser(ctx context.Context, userID string) (int, error) {
	uid, err := binuuid.Parse(userID)
	if err != nil {
		return 0, fmt.Errorf("user_id 不是合法 UUID: %w", err)
	}
	res := s.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("user_id = ? AND is_valid = 1", uid).
		Update("is_valid", false)
	if res.Error != nil {
		return 0, fmt.Errorf("吊销用户全部会话失败: %w", res.Error)
	}
	return int(res.RowsAffected), nil
}

// RevokeOthersByUser 一键登出其它设备。⭐ 保留当前会话。
func (s *sessionStore) RevokeOthersByUser(ctx context.Context, userID string, keepSessionID string) (int, error) {
	uid, err := binuuid.Parse(userID)
	if err != nil {
		return 0, fmt.Errorf("user_id 不是合法 UUID: %w", err)
	}
	res := s.db.WithContext(ctx).
		Model(&model.Session{}).
		// ⚠️ 必须排除当前会话 —— 否则用户点完自己也掉线,
		// 体验上等同于"这个按钮把我踹了"。
		Where("user_id = ? AND is_valid = 1 AND id <> ?", uid, keepSessionID).
		Update("is_valid", false)
	if res.Error != nil {
		return 0, fmt.Errorf("登出其它设备失败: %w", res.Error)
	}
	return int(res.RowsAffected), nil
}

func (s *sessionStore) ListByUser(ctx context.Context, userID string) ([]localauth.SessionRecord, error) {
	uid, err := binuuid.Parse(userID)
	if err != nil {
		return nil, fmt.Errorf("user_id 不是合法 UUID: %w", err)
	}
	var rows []model.Session
	err = s.db.WithContext(ctx).
		Where("user_id = ? AND is_valid = 1 AND expires_at > ?", uid, time.Now()).
		Order("last_active_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("列出会话失败: %w", err)
	}
	out := make([]localauth.SessionRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSessionRecord(r))
	}
	return out, nil
}

// toSessionRecord 把 DB 行映射成模块的非机密视图。
//
// ⛔ 刻意【不带】任何哈希 —— 哈希是存储层的内部事，
// 让它流出去只会增加泄漏面而没有任何用途。
func toSessionRecord(r model.Session) localauth.SessionRecord {
	return localauth.SessionRecord{
		ID:           fmt.Sprintf("%d", r.ID),
		UserID:       r.UserID.String(),
		CreatedAt:    r.CreatedAt,
		LastActiveAt: r.LastActiveAt,
		ExpiresAt:    r.ExpiresAt,
		DeviceInfo:   r.DeviceInfo,
		ClientIP:     r.IPAddress,
	}
}
