package voice

import (
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// dryRunVoiceDB 造一个只生成 SQL、不连库的 GORM 实例 (与 media/shared 的同名写法一致)。
//
// SkipInitializeWithVersion: 不去查服务端版本; DryRun: 只生成 SQL 不执行;
// DisableAutomaticPing: 开库时不 ping。三者合起来全程不连库。
func dryRunVoiceDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(
		mysql.New(mysql.Config{DSN: "dry:run@tcp(127.0.0.1:3306)/x", SkipInitializeWithVersion: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true},
	)
	if err != nil {
		t.Fatalf("构造 DryRun DB 失败: %v", err)
	}
	return db
}

// voiceTypeSQL 跑一遍 applyVoiceType 并把生成的 SQL 取出来。
func voiceTypeSQL(t *testing.T, voiceType string) string {
	t.Helper()
	var items []Voice
	stmt := applyVoiceType(dryRunVoiceDB(t).Model(&Voice{}), voiceType).Find(&items).Statement
	sql := stmt.SQL.String()
	if sql == "" {
		t.Fatal("没有生成 SQL, DryRun 没生效 —— 下面的断言全都不算数")
	}
	return sql
}

// ⛔⛔ 不传 = 【逐条等价于加这个参数之前】。
//
// 这是整个改动的兼容性承诺: 老客户端不带 voiceType, 生成的 SQL 里一个
// voice_type 字都不该多。⚠️ 违反它不会报任何错, 症状是"某些作品忽然不见了"。
func TestVoiceType_不传时不加任何条件(t *testing.T) {
	if sql := voiceTypeSQL(t, ""); strings.Contains(sql, "voice_type") {
		t.Fatalf("空 voiceType 不该产生任何 voice_type 条件, 实际: %s", sql)
	}
}

// ⭐ 阳性对照 —— 没有这条, 上面那条断言可以被"applyVoiceType 什么都不做"骗过。
func TestVoiceType_传了就必须进WHERE(t *testing.T) {
	sql := voiceTypeSQL(t, "hanmai")
	if !strings.Contains(sql, "voice_type") {
		t.Fatalf("voiceType=hanmai 必须落到 WHERE, 实际: %s", sql)
	}
}

// ⚠️⚠️ 条件必须带表名前缀 voice.voice_type。
//
// ListOrderBy 的查询 JOIN 了系列聚合子查询, ListByTagIDs 还会再套一层 voice_tags ——
// 裸的 voice_type 在 JOIN 下是 ambiguous column, 属【运行时】SQL 错误:
// 编译期看不出来, 不连库的单测也看不出来, 只有真打这个端点才会 500。
func TestVoiceType_条件必须带表名前缀(t *testing.T) {
	sql := voiceTypeSQL(t, "audio_drama")
	if !strings.Contains(sql, "voice.voice_type") && !strings.Contains(sql, "`voice`.`voice_type`") {
		t.Fatalf("voice_type 必须写成 voice.voice_type (JOIN 下否则 ambiguous), 实际: %s", sql)
	}
}

// ⭐ 值一律当【下游字面量】透传, ⛔ 网关与仓储都不做映射也不做校验。
//
// 传一个库里不存在的值只会查出空集 —— 那正是"传错了"该有的表现,
// 而多一层白名单意味着【每加一个新类型要改两处】, 必然漏掉一处。
func TestVoiceType_未知值也照样透传(t *testing.T) {
	if sql := voiceTypeSQL(t, "不存在的类型"); !strings.Contains(sql, "voice_type") {
		t.Fatalf("未知值也应照常生成条件 (查出空集), 实际: %s", sql)
	}
}
