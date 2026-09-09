package shared

import "testing"

// ⚠️ 这一条守的是【调用约定】而不是 SQL: 表名是拼进语句的, GORM 不转义表名。
// ⛔ 各 repository 必须用常量调它 —— 一旦有人把它接到请求参数上就是 SQL 注入。
// 这个测试本身证明不了那件事 (Go 类型系统管不了), 但它把这条约定钉在代码里,
// 让下一个人在改签名时看见。
func Test表名必须是常量_约定(t *testing.T) {
	const anime = "anime_tags" // ✅ 调用方应当长这样
	if anime == "" {
		t.Fatal("占位")
	}
}
