package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 后台「登录记录」页的查询: 全部账号的 user_logins, 与现在的登录失败计数。

// LoginFilter 列哪些登录记录。零值 = 全部。
type LoginFilter struct {
	Status string     // model.LoginStatusSuccess / LoginStatusFailed, 空 = 不限
	UserID binuuid.ID // 零值 = 所有账号
}

func (f LoginFilter) where() (string, []any) {
	cond, args := "1=1", []any{}
	if f.Status != "" {
		cond, args = cond+" AND l.login_status = ?", append(args, f.Status)
	}
	if !f.UserID.IsZero() {
		cond, args = cond+" AND l.user_id = ?", append(args, f.UserID)
	}
	return cond, args
}

// LoginAttemptRow 一次登录。Account 为 nil = 账号已经不在了。
type LoginAttemptRow struct {
	ID            int64
	LoginStatus   string
	FailureReason string
	DeviceInfo    string
	IPAddress     string
	LoginTime     time.Time
	Account       *AccountBrief `gorm:"-"`
}

func (r *AccountAdminRepository) ListLoginAttempts(ctx context.Context, f LoginFilter, offset, limit int) ([]LoginAttemptRow, error) {
	var rows []struct {
		LoginAttemptRow `gorm:"embedded"`
		UserID          *binuuid.ID
		Username        string
		Name            string
		AvatarURL       string
	}
	cond, args := f.where()
	// 先取这一页的编号再接账号: 接在外面, 排序与分页只碰登录表
	err := r.db.WithContext(ctx).Raw(`
SELECT l.id, l.login_status, COALESCE(l.failure_reason,'') AS failure_reason, COALESCE(l.device_info,'') AS device_info,
       COALESCE(l.ip_address,'') AS ip_address, l.login_time,
       u.id AS user_id, u.username, COALESCE(NULLIF(u.display_name,''), u.username) AS name, COALESCE(u.avatar_url,'') AS avatar_url
FROM (SELECT * FROM user_logins l WHERE `+cond+` ORDER BY l.login_time DESC, l.id DESC LIMIT ? OFFSET ?) l
LEFT JOIN users u ON u.id = l.user_id
ORDER BY l.login_time DESC, l.id DESC`, append(args, limit, offset)...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询登录记录失败: %w", err)
	}
	out := make([]LoginAttemptRow, len(rows))
	for i, row := range rows {
		out[i] = row.LoginAttemptRow
		if row.UserID != nil {
			out[i].Account = &AccountBrief{ID: *row.UserID, Username: row.Username, Name: row.Name, AvatarURL: row.AvatarURL}
		}
	}
	return out, nil
}

// LoginCounts 登录次数。
type LoginCounts struct{ Succeeded, Failed int64 }

// CountLoginAttempts userID 为零值时是所有账号。
func (r *AccountAdminRepository) CountLoginAttempts(ctx context.Context, userID binuuid.ID) (LoginCounts, error) {
	cond, args := LoginFilter{UserID: userID}.where()
	var out LoginCounts
	err := r.db.WithContext(ctx).Raw("SELECT COALESCE(SUM(l.login_status = ?),0) AS succeeded, COALESCE(SUM(l.login_status = ?),0) AS failed FROM user_logins l WHERE "+cond,
		append([]any{model.LoginStatusSuccess, model.LoginStatusFailed}, args...)...).Scan(&out).Error
	if err != nil {
		return out, fmt.Errorf("统计登录次数失败: %w", err)
	}
	return out, nil
}

// DeviceCount 一种设备登录成功了几次; Name 为空 = 认不出。
type DeviceCount struct {
	Name  string
	Count int64
}

func (r *AccountAdminRepository) CountLoginDevices(ctx context.Context, since time.Time, limit int) ([]DeviceCount, error) {
	var rows []DeviceCount
	err := r.db.WithContext(ctx).Raw("SELECT COALESCE(device_info,'') AS name, COUNT(*) AS count FROM user_logins WHERE login_status = ? AND login_time >= ? GROUP BY 1 ORDER BY count DESC, name LIMIT ?",
		model.LoginStatusSuccess, since, limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("统计登录设备失败: %w", err)
	}
	return rows, nil
}

// ListLoginAccounts 有登录记录的账号, 按名字排。
func (r *AccountAdminRepository) ListLoginAccounts(ctx context.Context, limit int) ([]AccountBrief, error) {
	var rows []AccountBrief
	err := r.db.WithContext(ctx).Raw("SELECT "+accountBriefColumns+" FROM users u WHERE EXISTS (SELECT 1 FROM user_logins l WHERE l.user_id = u.id) ORDER BY name, u.id LIMIT ?", limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询有登录记录的账号失败: %w", err)
	}
	return rows, nil
}

// notSendLimit 失败计数的两张表里还放着发验证码的次数限制 (localauth 的 VerificationGuard 写, 键带 send: 前缀),
// 那不是登录失败, 规则也不同, ⛔ 不能拿登录的退避规则去判断它们。
const notSendLimit = "f.`key` NOT LIKE 'send:%'"

// AccountFailureRow 一个被试过的用户名的失败计数。Account 为 nil = 对不上任何账号。
// ⛔ 不取出用户名的原文: 那是别人在登录框里填的, 常有误填的密码。
type AccountFailureRow struct {
	State   localauth.FailureState
	Account *AccountBrief
}

// ListAccountFailures 最后一次失败不早于 since 的, 新的在前。
func (r *AccountAdminRepository) ListAccountFailures(ctx context.Context, since time.Time, limit int) ([]AccountFailureRow, error) {
	var rows []struct {
		Count       int
		FirstFailAt time.Time
		LastFailAt  time.Time
		UserID      *binuuid.ID
		Username    string
		Name        string
		AvatarURL   string
	}
	// 用户名与账号的对应交给库按 username 的排序规则判断 (不分大小写), 与登录时查账号是同一种比较
	err := r.db.WithContext(ctx).Raw(`
SELECT f.count, f.first_fail_at, f.last_fail_at, u.id AS user_id, u.username, COALESCE(NULLIF(u.display_name,''), u.username) AS name, COALESCE(u.avatar_url,'') AS avatar_url
FROM `+TableFailureAccount+` f LEFT JOIN users u ON u.username = f.`+"`key`"+`
WHERE f.last_fail_at >= ? AND `+notSendLimit+` ORDER BY f.last_fail_at DESC LIMIT ?`, since, limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询账号的失败计数失败: %w", err)
	}
	out := make([]AccountFailureRow, len(rows))
	for i, row := range rows {
		out[i].State = localauth.FailureState{Count: row.Count, FirstFailAt: row.FirstFailAt, LastFailAt: row.LastFailAt}
		if row.UserID != nil {
			out[i].Account = &AccountBrief{ID: *row.UserID, Username: row.Username, Name: row.Name, AvatarURL: row.AvatarURL}
		}
	}
	return out, nil
}

// AddressFailureRow 一个 IP 的失败计数。
type AddressFailureRow struct {
	IP    string
	State localauth.FailureState
}

func (r *AccountAdminRepository) ListAddressFailures(ctx context.Context, since time.Time, limit int) ([]AddressFailureRow, error) {
	var rows []failureRow
	err := r.db.WithContext(ctx).Raw("SELECT * FROM "+TableFailureIP+" f WHERE f.last_fail_at >= ? AND "+notSendLimit+" ORDER BY f.last_fail_at DESC LIMIT ?", since, limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询 IP 的失败计数失败: %w", err)
	}
	out := make([]AddressFailureRow, len(rows))
	for i, row := range rows {
		out[i] = AddressFailureRow{IP: row.Key, State: row.state()}
	}
	return out, nil
}
