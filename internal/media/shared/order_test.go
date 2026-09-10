package shared

import "testing"

// ⭐ 第二排序键不是装饰 —— 它决定分页正确性。
//
// ⚠️ 本库的存量数据正踩在上面 (2026-09-10 实测):
// ura_anime 186 行中 181 行 created_at 相同, av 118/167, anime 60/105, albums 25/74。
// 只按一列排时, 同值行的相对顺序由数据库任意决定且不保证两次一致,
// 而分页靠"跳过前 N 行" ⇒ 翻页会跳行或重复。
func Test稳定排序_必须带主键第二键(t *testing.T) {
	got := StableOrder("created_at")
	if got != "created_at DESC, id DESC" {
		t.Fatalf("期望带 id 第二键, 实际 %q", got)
	}
	// ⛔ 对照: 不能只有一个键 —— 这正是修之前的形状。
	if got == "created_at DESC" {
		t.Fatal("只按一列排会让同值行顺序任意, 分页跳行")
	}
}

// ⚠️ 这条规则对【所有】排序列适用, 不只是 created_at ——
// favorite_count / view_count / rating 的重复值只会更多
// (大量作品的 view_count 都是 0)。
func Test稳定排序_适用于全部排序列(t *testing.T) {
	for _, col := range []string{"created_at", "release_date", "favorite_count", "view_count", "rating", "play_count"} {
		if got := StableOrder(col); got != col+" DESC, id DESC" {
			t.Fatalf("%s: 期望 %q, 实际 %q", col, col+" DESC, id DESC", got)
		}
	}
}
