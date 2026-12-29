package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 后台「谁被锁着」读的登录失败计数。表是身份内核的 (idp_local_counters, 它没有列出来的方法); 算不算锁着一律问内核的规则,
// ⛔ 这里不判。升级内核时要看一眼它有没有改这张表 (建表步骤的抄本测试会变红)。
//
// # 一个人会有好几条
//
// 账号维度的键是登录时提交的原文、它的规范写法、账号存着的写法, 或以一个零字节开头的:
//
//	\0fold:<名字>    大小写折叠之后的
//	\0user:<编号>    没有任何可登录标识的账号
//	\0device:…       某一台登录过的设备 —— 不是人, 不取
//	\0sha256:…       太长的登录名的摘要 —— 认不出是谁, 不取
//
// ⚠️ 原文可能是误填进登录名的口令: 对不上账号的只能给个数, ⛔ 不能把键交出去显示或写进日志。

// LoginCounter 一条登录失败计数。Account 为 nil = 对不上任何本地账号。
type LoginCounter struct {
	Key     string
	State   localaccount.CounterState
	Account *AccountBrief
}

// 名字对账号的比较交给库按 users 的排序规则做 (不分大小写), 与登录时找人是同一种比较。
// 邮箱只认验证过的 (登录也只认它)。
const accountCounterQuery = `
SELECT c.counter_key, c.fail_count, c.first_fail_at, c.decay_from,
       u.id, u.username, COALESCE(NULLIF(u.display_name,''), u.username) AS name, COALESCE(u.avatar_url,'') AS avatar_url
FROM (
  SELECT counter_key, fail_count, first_fail_at, decay_from,
         CONVERT(IF(LEFT(counter_key,6) = CONCAT(CHAR(0),'fold:'), SUBSTR(counter_key,7), counter_key) USING utf8mb4) COLLATE utf8mb4_general_ci AS login_name,
         IF(LEFT(counter_key,6) = CONCAT(CHAR(0),'user:'), UNHEX(REPLACE(SUBSTR(counter_key,7),'-','')), NULL) AS user_id
  FROM idp_local_counters
  WHERE dimension = ? AND decay_from >= ? AND LEFT(counter_key,8) NOT IN (CONCAT(CHAR(0),'device:'), CONCAT(CHAR(0),'sha256:'))
  ORDER BY decay_from DESC LIMIT ?
) c
LEFT JOIN users by_name  ON by_name.kind = 1 AND by_name.username = c.login_name
LEFT JOIN users by_email ON by_email.kind = 1 AND by_email.email_verified = 1 AND by_email.email = c.login_name
LEFT JOIN users by_id    ON by_id.kind = 1 AND by_id.id = c.user_id
LEFT JOIN users u        ON u.id = COALESCE(by_name.id, by_email.id, by_id.id)`

// ListAccountCounters 账号维度的计数, 起点不早于 since 的, 新的在前; userID 不是零值时只要对得上他的。
func (r *AccountAdminRepository) ListAccountCounters(ctx context.Context, since time.Time, userID binuuid.ID, limit int) ([]LoginCounter, error) {
	query, args := accountCounterQuery, []any{string(localaccount.CounterLoginAccount), since.Unix(), limit}
	if !userID.IsZero() {
		query, args = query+" WHERE u.id = ?", append(args, userID)
	}
	var rows []struct {
		CounterRow `gorm:"embedded"`
		ID         *binuuid.ID
		Username   string
		Name       string
		AvatarURL  string
	}
	if err := r.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询账号的登录失败计数: %w", err)
	}
	out := make([]LoginCounter, len(rows))
	for i, row := range rows {
		out[i] = row.counter()
		if row.ID != nil {
			out[i].Account = &AccountBrief{ID: *row.ID, Username: row.Username, Name: row.Name, AvatarURL: row.AvatarURL}
		}
	}
	return out, nil
}

// ListSourceCounters 来源维度的计数 (键就是来源地址, 见 pkg/clientsource.KeyOf), 新的在前。
func (r *AccountAdminRepository) ListSourceCounters(ctx context.Context, since time.Time, limit int) ([]LoginCounter, error) {
	var rows []CounterRow
	err := r.db.WithContext(ctx).Raw(`SELECT counter_key, fail_count, first_fail_at, decay_from FROM idp_local_counters
WHERE dimension = ? AND decay_from >= ? ORDER BY decay_from DESC LIMIT ?`, string(localaccount.CounterLoginSource), since.Unix(), limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询来源的登录失败计数: %w", err)
	}
	out := make([]LoginCounter, len(rows))
	for i, row := range rows {
		out[i] = row.counter()
	}
	return out, nil
}

// CounterRow 表里的一行; 两个时刻是 Unix 秒。⚠️ 名字要大写: GORM 不看小写名字的内嵌结构, 读出来全是零值, 不报错。
type CounterRow struct {
	CounterKey  []byte
	FailCount   int
	FirstFailAt int64
	DecayFrom   int64
}

func (r CounterRow) counter() LoginCounter {
	return LoginCounter{Key: string(r.CounterKey), State: localaccount.CounterState{
		Count: r.FailCount, FirstFailAt: time.Unix(r.FirstFailAt, 0), DecayFrom: time.Unix(r.DecayFrom, 0),
	}}
}
