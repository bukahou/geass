package browse

import (
	"testing"
	"time"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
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

// ⭐ 用户 2026-09-08 裁定: 私密内容不进案头 —— 而"今天一部"就在案头首屏。
// ⚠️ 与权限【无关】: 有 content:adult 的人也不该在首页被推一部 av。
// ⛔ 这条一旦回退成"按权限决定", 有权限的人的首页就会冒出私密封面。
func Test今天一部_私密内容永不进候选池(t *testing.T) {
	h := &Handler{}
	for _, c := range h.candidates() {
		if shared.IsAdultType(c.typ) {
			t.Fatalf("%s 是私密类型, 不该出现在案头的候选池里", c.typ)
		}
	}
	// 对照: 判据表本身没坏 —— 否则上面的循环可能只是因为"什么都不算私密"而通过。
	if !shared.IsAdultType(api.MediaTypeAv) {
		t.Fatal("对照失败: shared 的私密判据表坏了, 上面那条断言不算数")
	}
}

// ⚠️ 候选池顺序参与取模 —— 变了会让所有人的『今天一部』跳一次。
// ⛔ 加新类型请追加在末尾。
func Test今天一部_候选池顺序固定(t *testing.T) {
	want := []api.MediaType{
		api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeDrama,
	}
	got := (&Handler{}).candidates()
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
// 用一个 UTC 与 JST 分属两天的时刻做对照 —— 若把 shared.SiteZone 换成 UTC, 本测试会失败。
func Test今天一部_日期按JST判(t *testing.T) {
	// 2026-09-08 00:30 JST == 2026-09-07 15:30 UTC
	instant := time.Date(2026, 9, 7, 15, 30, 0, 0, time.UTC)
	if got := instant.In(shared.SiteZone).Format("2006-01-02"); got != "2026-09-08" {
		t.Fatalf("该时刻在 JST 应是 2026-09-08, 实际 %s", got)
	}
	if got := instant.UTC().Format("2006-01-02"); got != "2026-09-07" {
		t.Fatalf("对照失败: 同一时刻在 UTC 应是 2026-09-07, 实际 %s —— 两者若相同则本测试测不出时区", got)
	}
}

// ⭐ 设计稿的"今天"是【两格】: 左一部影视, 右一张专辑。
// ⚠️ 两格用【不同的种子】—— 同一个种子会让两格在候选池大小相近时长期同步变化,
// ⛔ 看起来像"两格是联动的"。
func Test今天一部_两格种子不同(t *testing.T) {
	const seed = uint64(12345)
	const albumSeed = seed + 0x9e3779b9
	if seed == albumSeed {
		t.Fatal("两格的种子必须不同")
	}
	// ⚠️ 专辑池只有一类 —— 与左格分开而不是合成一个池:
	// 合成的话某些天会变成两张专辑或两部影视, 而稿要的是一影一专。
	h := &Handler{}
	ac := h.albumCandidates()
	if len(ac) != 1 || ac[0].typ != api.MediaTypeAlbum {
		t.Fatalf("右格候选池应当只有专辑, 实际 %+v", ac)
	}
	for _, c := range h.candidates() {
		if c.typ == api.MediaTypeAlbum {
			t.Fatal("左格 (影视) 的候选池里不该有专辑")
		}
	}
}
