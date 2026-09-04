package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/pkg/localauth"
)

// NewFailureStore 返回一个落库的 localauth.FailureStore。
//
// # 为什么是两张表而不是一张带维度列的表
//
// 两个维度对键的要求不同, 混在一张表里就没法分别满足:
//
//   - 账号维度的键是【用户提交的字符串】, 它的排序规则必须与 users.username
//     一致 —— 否则同一个用户会占两个计数桶 (退避被绕开), 或两个用户共用一个桶
//     (打 A 锁死 B)。两个方向都已在本库实测复现, 见证串见 _test.go。
//   - IP 维度的键是 IP 字符串, 没有折叠问题, 也不该被账号那边的折叠规则影响。
//
// 而更根本的一条: 两个维度必须是【两个独立的计数器】, 不得合成一个复合键。
// 复合键 (IP, 账号) 被两个维度的轮换分别绕开 —— 换用户名一个新键, 换 IP
// 也一个新键 —— 严格弱于任一单键。
//
// # 表结构 (两张同形)
//
//	`key`         VARCHAR(255) NOT NULL          -- 账号表须带 COLLATE, 见下
//	count         INT          NOT NULL DEFAULT 0
//	first_fail_at DATETIME     NOT NULL
//	last_fail_at  DATETIME     NOT NULL
//	PRIMARY KEY (`key`)
//	KEY idx_last_fail (last_fail_at)             -- 清理用
//
// ⛔ 账号表的 `key` 列必须显式写 COLLATE 且等于 users.username 的排序规则,
// 不得继承服务器默认值。两处实测:
//
//	本地 MySQL: users.username=utf8mb4_general_ci, 服务器默认=utf8mb4_0900_ai_ci
//	生产 TiDB : users.username=utf8mb4_general_ci, 服务器默认=utf8mb4_bin
//
// ⛔ 生产那一行是最坏情况: utf8mb4_bin 逐字节比较, 于是 alice / Alice / ALICE
// 各占一个计数桶, 而 users 把它们当同一个账号 —— 长度 N 的用户名有 2^N 个
// 写法, 退避被完全绕开。(bukahou/Bukahou 在生产库里就是这样一个真实账号。)
//
// ⚠️ 而且这个漂移在本地【看起来没那么严重】: 本地服务器默认值也折叠大小写,
// 拿 alice/ALICE 自查会通过。所以「本地试过没事」证明不了生产没事。
// 建表成功、读写正常、无报错, 唯一的症状就是防护变松 —— 只能靠 DDL 钉死。
func NewFailureStore(db *gorm.DB, table string) localauth.FailureStore {
	return &failureStore{db: db, table: table}
}

// 两张表的表名。
const (
	TableFailureAccount = "login_failures_account"
	TableFailureIP      = "login_failures_ip"
)

type failureStore struct {
	db    *gorm.DB
	table string
}

type failureRow struct {
	Key         string    `gorm:"column:key"`
	Count       int       `gorm:"column:count"`
	FirstFailAt time.Time `gorm:"column:first_fail_at"`
	LastFailAt  time.Time `gorm:"column:last_fail_at"`
}

func (s *failureStore) Peek(ctx context.Context, key string) (localauth.FailureState, error) {
	var row failureRow
	err := s.db.WithContext(ctx).
		Table(s.table).
		Where("`key` = ?", key).
		Take(&row).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 没有记录 = 零计数, 不是错误。
		return localauth.FailureState{}, nil
	}
	if err != nil {
		return localauth.FailureState{}, fmt.Errorf("读取失败计数: %w", err)
	}
	return localauth.FailureState{
		Count:       row.Count,
		FirstFailAt: row.FirstFailAt,
		LastFailAt:  row.LastFailAt,
	}, nil
}

// Bump 原子自增。
//
// ⚠️ 必须是单条语句。写成「先 Peek 再 Save」在多副本下有读-改-写竞态:
// gateway 跑 3 副本时, 并发的失败请求可能都读到同一个旧值, 最终只 +1 ——
// 计数丢失, 而这个丢失没有任何症状, 只是防护变松了。
//
// 自增之后再读一次是为了拿到【自增后】的状态: 判定依赖的是新值。
// 这两步之间即使有别的请求插进来, 拿到的也只会是一个更大的计数 ——
// 更保守, 不会误放行。
func (s *failureStore) Bump(ctx context.Context, key string, now time.Time) (localauth.FailureState, error) {
	sql := fmt.Sprintf(
		"INSERT INTO `%s` (`key`, count, first_fail_at, last_fail_at) VALUES (?, 1, ?, ?) "+
			"ON DUPLICATE KEY UPDATE count = count + 1, last_fail_at = VALUES(last_fail_at)",
		s.table)

	if err := s.db.WithContext(ctx).Exec(sql, key, now, now).Error; err != nil {
		return localauth.FailureState{}, fmt.Errorf("累加失败计数: %w", err)
	}
	return s.Peek(ctx, key)
}

func (s *failureStore) Reset(ctx context.Context, key string) error {
	err := s.db.WithContext(ctx).
		Table(s.table).
		Where("`key` = ?", key).
		Delete(nil).Error
	if err != nil {
		return fmt.Errorf("清除失败计数: %w", err)
	}
	return nil
}

// PurgeFailuresBefore 删除 last_fail_at 早于 cutoff 的行, 返回删除行数。
//
// ⚠️ cutoff 必须【显著早于】now 减去最长退避窗口 —— 换句话说保留期要显著
// 长于最长退避窗口。否则清理会把还在生效的退避状态抹掉, 等于给攻击者一次
// 免费重置, 而那正好是这张表要防的事。
//
// ⛔ 也不要把这张表并进任何「所有表统一保留期」的清理任务:
// 它的保留期由退避窗口决定, 与业务表无关。
func PurgeFailuresBefore(ctx context.Context, db *gorm.DB, table string, cutoff time.Time) (int64, error) {
	res := db.WithContext(ctx).
		Table(table).
		Where("last_fail_at < ?", cutoff).
		Delete(nil)
	if res.Error != nil {
		return 0, fmt.Errorf("清理失败计数: %w", res.Error)
	}
	return res.RowsAffected, nil
}
