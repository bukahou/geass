package admin

import (
	"context"
	"fmt"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 账号的名字与观看。账号资料一律从视图 admin_accounts 取, ⛔ 不读 users 表 (里面有口令哈希, 后台的连库账号也没有它的权限);
// 权限、设备、登录、锁定都归 user 服务, 这里不碰。

// AccountName 显示一个人要的几项。
type AccountName struct {
	ID        binuuid.ID
	Name      string // 显示名, 没设的给用户名
	AvatarURL string
}

// listAccountNames 不在了的账号没有。
func (r *Repository) listAccountNames(ctx context.Context, ids []binuuid.ID) (map[binuuid.ID]AccountName, error) {
	out := make(map[binuuid.ID]AccountName, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []AccountName
	err := r.db.WithContext(ctx).Raw("SELECT id, COALESCE(NULLIF(display_name,''), username) AS name, COALESCE(avatar_url,'') AS avatar_url FROM admin_accounts WHERE id IN ?", ids).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询账号的名字失败: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}

// CountAccounts 账号总数。
func (r *Repository) CountAccounts(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM admin_accounts").Scan(&n).Error; err != nil {
		return 0, fmt.Errorf("统计账号数失败: %w", err)
	}
	return n, nil
}

// AccountWatching 一个账号一共看了多久、最近一次什么时候看的。
type AccountWatching struct {
	UserID        binuuid.ID
	Seconds       int64
	LastWatchedAt *time.Time
}

// ListAccountWatching 没看过的不在结果里。
func (r *Repository) ListAccountWatching(ctx context.Context, ids []binuuid.ID) ([]AccountWatching, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []AccountWatching
	err := r.db.WithContext(ctx).Raw("SELECT user_id, SUM(seconds) AS seconds, MAX(started_at) AS last_watched_at FROM watch_log WHERE user_id IN ? GROUP BY user_id", ids).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询账号的观看时长失败: %w", err)
	}
	return rows, nil
}

// CountViewers 窗口内看过东西的账号数 (已经不在了的账号不算)。
func (r *Repository) CountViewers(ctx context.Context, w dayWindow) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Raw("SELECT COUNT(DISTINCT l.user_id) FROM watch_log l JOIN admin_accounts u ON u.id = l.user_id WHERE "+watchLogWindow, w.args()...).Scan(&n).Error
	if err != nil {
		return 0, fmt.Errorf("统计看过东西的账号失败: %w", err)
	}
	return n, nil
}

// accountCounts 看过几部 (播放历史)、收藏几部。
type accountCounts struct{ WatchedWorks, Favorites int64 }

func (r *Repository) countAccountWorks(ctx context.Context, id binuuid.ID) (accountCounts, error) {
	var out accountCounts
	err := r.db.WithContext(ctx).Raw(`
SELECT (SELECT COUNT(DISTINCT media_type, media_id) FROM history WHERE user_id = ?) AS watched_works,
       (SELECT COUNT(*) FROM favorites WHERE user_id = ?) AS favorites`, id, id).Scan(&out).Error
	if err != nil {
		return out, fmt.Errorf("统计账号看过与收藏的作品失败: %w", err)
	}
	return out, nil
}
