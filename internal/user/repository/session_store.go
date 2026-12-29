package repository

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
func NewSessionStore(db *gorm.DB, opts ...SessionStoreOption) localauth.SessionStore {
	s := &sessionStore{db: db}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// SessionStoreOption 会话存储的可选设置。
type SessionStoreOption func(*sessionStore)

// WithReuseGrace 刚被换下的 refresh 在这段时间内再来, 重新发一把而不判重放; 0 = 不宽限 (缺省)。
//
// ⭐ 为什么需要: 续期的回答丢在路上 (断网、应用被杀、页面关掉) 时, 服务端已经换了, 客户端手里却只有旧的;
// 它照约定重试就会被判成重放, 全部设备被登出。
// ⚠️ 窗口从换下那一刻算, ⛔ 不因再用而延长; 过了就照重放处理。
func WithReuseGrace(d time.Duration) SessionStoreOption {
	return func(s *sessionStore) { s.reuseGrace = d }
}

type sessionStore struct {
	db         *gorm.DB
	reuseGrace time.Duration
}

// SessionOrigin 一条会话是怎么登录来的。前两项建会话时一起写进那一行。
type SessionOrigin struct {
	// AuthenticatedAt 认证完成的时刻; 零值 = 不知道 (存 NULL)
	AuthenticatedAt time.Time
	// Upstream 经哪个上游; 空 = 不是第三方登录 (存 NULL)
	Upstream string
	// Password 口令登录比对的是哪一份口令, 写完会话还要再比一次; nil = 不比 (不是凭口令登录, 或口令是这个人刚刚设的)
	Password *CheckedPassword
}

type sessionOriginKey struct{}

// WithSessionOrigin 让接下来在这个 ctx 上建的会话带上来历。
//
// 走 ctx 是因为会话由 localauth.SessionGuard 建, 它交给存储的记录没有这两个字段。⛔ 不改成建完再补一次更新:
// 补的那一次失败, 就留下一条说不清来历的会话。
func WithSessionOrigin(ctx context.Context, origin SessionOrigin) context.Context {
	return context.WithValue(ctx, sessionOriginKey{}, origin)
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
	if origin, ok := ctx.Value(sessionOriginKey{}).(SessionOrigin); ok {
		// 往下取整: 四舍五入的话, 认证时刻会跑到将来去
		row.AuthenticatedAt, row.Upstream = wholeSecond(origin.AuthenticatedAt), nilIfEmpty(origin.Upstream)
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

	if rec, ok, err := s.reissue(ctx, oldHash, newHash, newExpiry, now); err != nil || ok {
		if err != nil {
			return localauth.SessionRecord{}, localauth.RotateUnknown, err
		}
		return rec, localauth.RotateRotated, nil
	}

	// ⭐ 没轮换到。先查【上一个】哈希 —— 命中它说明这个 token 已经被换走过; 会话还有效的话, 就是有第二方在用同一条链,
	// 那才是重放。
	//
	// ⛔ 会话已经不在了 (退出、改密之后踢掉、过期) 的不算: 那条链已经死了, 没有要踢出去的人。判成重放会把这个人的全部会话
	// 吊掉 —— 一个标签页改了密码、换上新登录, 另一个标签页拿着更早的令牌来续期, 就把刚换上的也踢了。
	//
	// ⚠️ 顺序不能反 —— 必须先 prev 后当前。两列在 256 bit 随机下不会撞,
	// 但把"被换走过"判在前面, 保证了歧义时倒向更保守的那一侧。
	var replaced model.Session
	err = s.db.WithContext(ctx).
		Where("prev_refresh_hash = ?", oldHash).Take(&replaced).Error
	if err == nil {
		outcome := localauth.RotateRevoked
		if replaced.IsValid && replaced.ExpiresAt.After(now) {
			outcome = localauth.RotateReplayed
		}
		return localauth.SessionRecord{UserID: replaced.UserID.String()}, outcome, nil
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

// justReplaced 「刚被换下的那一把、会话还有效」的条件: 上一个哈希对得上, 且换下的时刻还在宽限内。
// 换下的时刻就是 last_active_at: 会话有效期间只有轮换 (与紧跟着的补设备名) 会写它。
const justReplaced = "prev_refresh_hash = ? AND last_active_at >= ? AND " + liveSession

// reissue 宽限内拿刚被换下的那一把来换: 把会话的当前哈希换成新的, 丢在路上的那一把随之作废。ok=false = 不在宽限内。
//
// ⭐ 上一个哈希与换下的时刻都不动: 这一把在宽限内还能再来 (回答可能又丢一次), 但窗口不会因此往后推。
// ⭐ 条件里不带当前哈希: 同时来几个时各换各的, 最后一个算数, ⛔ 不会有一方落到下面被判成重放。
func (s *sessionStore) reissue(ctx context.Context, oldHash, newHash []byte, newExpiry, now time.Time) (localauth.SessionRecord, bool, error) {
	row, found, err := s.findJustReplaced(ctx, oldHash, now)
	if err != nil || !found {
		return localauth.SessionRecord{}, false, err
	}
	res := s.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND "+justReplaced, row.ID, oldHash, now.Add(-s.reuseGrace), now).
		Updates(map[string]any{
			"refresh_hash": newHash,
			"expires_at":   newExpiry,
			// ⚠️ 必须显式写回原值: 列上有 ON UPDATE CURRENT_TIMESTAMP, 不写就会被推到现在
			"last_active_at": row.LastActiveAt,
		})
	if res.Error != nil {
		return localauth.SessionRecord{}, false, fmt.Errorf("宽限内重新发放失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return localauth.SessionRecord{}, false, nil // 读到之后退出了, 或刚好过了宽限
	}
	slog.InfoContext(ctx, "刚换下的 refresh token 又来续期, 在宽限内重新发放", "session_id", row.ID, "replaced_ago", now.Sub(row.LastActiveAt).String())
	row.RefreshHash = newHash
	row.ExpiresAt = newExpiry
	return toSessionRecord(row), true, nil
}

func (s *sessionStore) findJustReplaced(ctx context.Context, hash []byte, now time.Time) (model.Session, bool, error) {
	var row model.Session
	if s.reuseGrace <= 0 {
		return row, false, nil
	}
	err := s.db.WithContext(ctx).Where(justReplaced, hash, now.Add(-s.reuseGrace), now).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, false, nil
	}
	if err != nil {
		return row, false, fmt.Errorf("查询刚换下的会话失败: %w", err)
	}
	return row, true, nil
}

// FindByHash 这一把能不能续期、是哪条会话: 当前的那一把, 或宽限内刚被换下的那一把 (与 Rotate 认的一样)。
func (s *sessionStore) FindByHash(ctx context.Context, hash []byte) (localauth.SessionRecord, bool, error) {
	var row model.Session
	now := time.Now()
	err := s.db.WithContext(ctx).
		Where("refresh_hash = ? AND "+liveSession, hash, now).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		replaced, found, err := s.findJustReplaced(ctx, hash, now)
		if err != nil || !found {
			return localauth.SessionRecord{}, false, err
		}
		return toSessionRecord(replaced), true, nil
	}
	if err != nil {
		return localauth.SessionRecord{}, false, fmt.Errorf("查询会话失败: %w", err)
	}
	return toSessionRecord(row), true, nil
}

// RevokeByHash 登出。⚠️ 找不到时返回 nil —— 登出是幂等的，
// 而且「这个 token 存不存在」本身就是不该泄漏的信息。
//
// ⭐ 宽限内刚被换下的那一把也认: 续期的回答丢了就去退出时, 客户端手里只有它。
func (s *sessionStore) RevokeByHash(ctx context.Context, hash []byte) error {
	err := s.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("refresh_hash = ?", hash).
		Update("is_valid", false).Error
	if err != nil {
		return fmt.Errorf("吊销会话失败: %w", err)
	}
	if s.reuseGrace <= 0 {
		return nil
	}
	now := time.Now()
	err = s.db.WithContext(ctx).
		Model(&model.Session{}).
		Where(justReplaced, hash, now.Add(-s.reuseGrace), now).
		Update("is_valid", false).Error
	if err != nil {
		return fmt.Errorf("吊销刚换下的会话失败: %w", err)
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
