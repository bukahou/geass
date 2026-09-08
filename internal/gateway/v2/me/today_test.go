package me

import (
	"testing"
	"time"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ⭐ 核心性质: 同一个人同一天永远是同一部, 换人或换天才变。
// ⚠️ 断言的是【种子】而不是最终那张卡 —— 卡还取决于库里有什么,
// 而这条测试要守的是"确定性"本身。
func Test今天一部_种子确定且随人随天变化(t *testing.T) {
	a := hashOf("user-1|2026-09-08")
	if a != hashOf("user-1|2026-09-08") {
		t.Fatal("同一个人同一天必须得到同一个种子")
	}
	if a == hashOf("user-2|2026-09-08") {
		t.Fatal("不同用户应得到不同种子 —— 否则全站同一天看到同一部")
	}
	if a == hashOf("user-1|2026-09-09") {
		t.Fatal("换一天应得到不同种子")
	}
}

// ⚠️ 必须是【进程间稳定】的散列: 网关是多副本的,
// 用 maphash 那种带随机种子的实现会让同一个人刷新时在不同 Pod 拿到不同的卡。
// 这里钉死一个具体值 —— 换实现时它会失败, 那正是提醒。
func Test今天一部_散列跨进程稳定(t *testing.T) {
	const want = uint64(0x56c6309a79ed1356) // fnv64a("geass"), 用独立实现 (python) 算过, 不是抄测试输出
	if got := hashOf("geass"); got != want {
		t.Fatalf("散列值变了 (%#x != %#x) —— 换实现会让所有人的『今天一部』跳一次, 且多副本之间不再一致", got, want)
	}
}

// ⚠️ 候选池按权限收窄, 而不是"挑出来再换一部":
// 后者会让挑中成人内容的那些天全部退化成固定的某几部。
func Test今天一部_无权时成人类型整类不参与(t *testing.T) {
	h := &Handler{}
	no := h.candidates(false)
	for _, c := range no {
		if c.adult {
			t.Fatalf("无 content:adult 时 %s 不该出现在候选池", c.typ)
		}
	}
	yes := h.candidates(true)
	if len(yes) <= len(no) {
		t.Fatalf("对照失败: 有权限时候选池 (%d) 应比无权限 (%d) 大", len(yes), len(no))
	}
	// 有权限时成人类型确实在里面 (否则上面的"大"可能来自别的原因)。
	found := false
	for _, c := range yes {
		if c.typ == api.MediaTypeAv {
			found = true
		}
	}
	if !found {
		t.Fatal("有权限时 av 应在候选池里")
	}
}

// ⚠️ 候选池顺序参与取模 —— 变了会让所有人的『今天一部』跳一次。
// ⛔ 加新类型请追加在末尾。
func Test今天一部_候选池顺序固定(t *testing.T) {
	want := []api.MediaType{
		api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeDrama,
		api.MediaTypeAv, api.MediaTypeUraanime,
	}
	got := (&Handler{}).candidates(true)
	if len(got) != len(want) {
		t.Fatalf("候选池有 %d 类, 期望 %d", len(got), len(want))
	}
	for i := range want {
		if got[i].typ != want[i] {
			t.Fatalf("第 %d 位应是 %s, 实际 %s —— 顺序变了会让所有人的『今天』跳一次", i, want[i], got[i].typ)
		}
	}
}

// ⚠️ "今天"按 JST 判, 不按容器的本地时区 (容器里是 UTC)。
// 用一个 UTC 与 JST 分属两天的时刻做对照 —— 若把 jst 换成 UTC, 本测试会失败。
func Test今天一部_日期按JST判(t *testing.T) {
	// 2026-09-08 00:30 JST == 2026-09-07 15:30 UTC
	instant := time.Date(2026, 9, 7, 15, 30, 0, 0, time.UTC)
	if got := instant.In(jst).Format("2006-01-02"); got != "2026-09-08" {
		t.Fatalf("该时刻在 JST 应是 2026-09-08, 实际 %s", got)
	}
	if got := instant.UTC().Format("2006-01-02"); got != "2026-09-07" {
		t.Fatalf("对照失败: 同一时刻在 UTC 应是 2026-09-07, 实际 %s —— 两者若相同则本测试测不出时区", got)
	}
}
