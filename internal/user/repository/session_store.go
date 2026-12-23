package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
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

// liveSession 「登录中」的条件 (一个参数: 现在)。列设备、按令牌查、数设备数都用它。
const liveSession = "is_valid = 1 AND expires_at > ?"

// countLiveSessions 每个用户登录中的会话数; 一条都没有的不在结果里。
func countLiveSessions(ctx context.Context, db *gorm.DB, userIDs []binuuid.ID) (map[string]int32, error) {
	out := make(map[string]int32, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		UserID binuuid.ID
		N      int32
	}
	err := db.WithContext(ctx).Raw("SELECT user_id, COUNT(*) AS n FROM user_sessions WHERE user_id IN ? AND "+liveSession+" GROUP BY user_id", userIDs, time.Now()).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("统计登录中的设备失败: %w", err)
	}
	for _, row := range rows {
		out[row.UserID.String()] = row.N
	}
	return out, nil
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
// ⭐ 判定靠【带条件的单条 UPDATE + 受影响行数】:
//
//	UPDATE ... SET prev_refresh_hash = refresh_hash, refresh_hash = ?
//	WHERE id = ? AND refresh_hash = ? AND is_valid = 1 AND expires_at > ?
//
// ⛔ 绝不能改成「先 SELECT 判断有没有, 再无条件 UPDATE」——
// 那是 TOCTOU：两个并发刷新都会查到有效，然后各自签出一个新 token，
// 于是一条会话分裂成两条，而重放检测从此对这条会话失去意义。
// UPDATE 之前那次 SELECT 只用来取出返回值要的字段, ⛔ 不参与判定:
// 两个并发刷新都会读到有效, 但条件里仍带着旧哈希, 只有一方受影响行数为 1,
// 另一方落到下面的失配分类 (判成重放)。
//
// ⭐ 为什么先读而不是提交后读回: 读回失败时 UPDATE 已提交, 旧哈希已进 prev 列,
// 却只能报存储故障 —— 客户端拿旧 token 重试会命中 prev 被判成重放, 全部会话被吊销。
// 先读则会失败的读都在写之前, 失败时旧 token 原样有效。
//
// ⚠️⚠️ 失配时【必须分清 Replayed 与 Revoked】—— 两者处置相反,
// 见 localauth.RotateOutcome。搞混的代价是"登出其它设备"变成全员掉线。
func (s *sessionStore) Rotate(
	ctx context.Context, oldHash, newHash []byte, newExpiry time.Time,
) (localauth.SessionRecord, localauth.RotateOutcome, error) {
	now := time.Now()
	var row model.Session
	err := s.db.WithContext(ctx).
		Where("refresh_hash = ? AND is_valid = 1 AND expires_at > ?", oldHash, now).
		Take(&row).Error
	switch {
	case err == nil:
		res := s.db.WithContext(ctx).
			Model(&model.Session{}).
			Where("id = ? AND refresh_hash = ? AND is_valid = 1 AND expires_at > ?", row.ID, oldHash, now).
			Updates(map[string]any{
				// ⚠️ 用 gorm.Expr 引用列自身 —— 必须在同一条语句里完成
				// 「把当前哈希挪到 prev、写入新哈希」，⛔ 不能分两步。
				"prev_refresh_hash": gorm.Expr("refresh_hash"),
				"refresh_hash":      newHash,
				"expires_at":        newExpiry,
				"last_active_at":    now,
			})
		if res.Error != nil {
			return localauth.SessionRecord{}, localauth.RotateUnknown,
				fmt.Errorf("轮换会话失败: %w", res.Error)
		}
		if res.RowsAffected == 1 {
			// ⭐ 用先读出的行加上刚写入的值组装 —— 其余列 (id / user_id / created_at / 设备) 轮换不改。
			row.PrevRefreshHash = row.RefreshHash
			row.RefreshHash = newHash
			row.ExpiresAt = newExpiry
			row.LastActiveAt = now
			return toSessionRecord(row), localauth.RotateRotated, nil
		}
		// 读到之后被并发的轮换 / 吊销抢先 —— 与没读到一样, 交给下面分类。
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return localauth.SessionRecord{}, localauth.RotateUnknown,
			fmt.Errorf("读取待轮换的会话失败: %w", err)
	}

	// ⭐ 没轮换到。先查【上一个】哈希 —— 命中它说明这个 token 已经被换走过,
	// 也就是存在第二方在用同一条链, 那才是重放。
	//
	// ⛔ 这里【不加 is_valid = 1】: 一条已被吊销的会话, 它的 prev 哈希
	// 同样能告诉我们归属, 而"已吊销"恰恰是重放最可能命中的状态。
	//
	// ⚠️ 顺序不能反 —— 必须先 prev 后当前。两列在 256 bit 随机下不会撞,
	// 但把"被换走过"判在前面, 保证了歧义时倒向更保守的那一侧。
	var replayed model.Session
	err = s.db.WithContext(ctx).
		Where("prev_refresh_hash = ?", oldHash).Take(&replayed).Error
	if err == nil {
		return localauth.SessionRecord{UserID: replayed.UserID.String()},
			localauth.RotateReplayed, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return localauth.SessionRecord{}, localauth.RotateUnknown,
			fmt.Errorf("反查会话归属失败: %w", err)
	}

	// 命中【当前】哈希 = 这个 token 从没被换走过, 只是会话已经死了
	// (自己登出 / 被别的设备登出 / 过期)。⛔ 这【不是】重放,
	// 吊销全部会话在这里没有任何东西可保护, 只会把用户自己踢下线。
	var revoked model.Session
	err = s.db.WithContext(ctx).
		Where("refresh_hash = ?", oldHash).Take(&revoked).Error
	if err == nil {
		return localauth.SessionRecord{UserID: revoked.UserID.String()},
			localauth.RotateRevoked, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return localauth.SessionRecord{}, localauth.RotateUnknown,
			fmt.Errorf("反查会话归属失败: %w", err)
	}

	// 完全找不到 —— 这个 token 从来不存在, 或行已被清理。
	return localauth.SessionRecord{}, localauth.RotateUnknown, nil
}

func (s *sessionStore) FindByHash(ctx context.Context, hash []byte) (localauth.SessionRecord, bool, error) {
	var row model.Session
	err := s.db.WithContext(ctx).
		Where("refresh_hash = ? AND "+liveSession, hash, time.Now()).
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
		Where("user_id = ? AND "+liveSession, uid, time.Now()).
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
