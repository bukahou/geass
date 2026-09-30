package browse

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

var t0 = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)

func item(mt api.MediaType, id int64, minutes int) mixedItem {
	return mixedItem{mediaType: mt, id: id, createdAt: t0.Add(time.Duration(minutes) * time.Minute),
		card: api.MediaCard{MediaType: mt, MediaId: id}}
}

// ⭐⭐ 同刻导入的行跨类时必须有确定顺序 —— 存量数据里整批同刻导入是常态。
// 只按时间排的话同刻的跨类行顺序任意, 翻页跳行或重复且零报错。
func Test混排_同刻行按类型固定顺序再按id倒序(t *testing.T) {
	got, _ := mergeMixed(map[api.MediaType][]mixedItem{
		api.MediaTypeMovie: {item(api.MediaTypeMovie, 9, 0)},
		api.MediaTypeAnime: {item(api.MediaTypeAnime, 5, 0), item(api.MediaTypeAnime, 3, 0)},
		api.MediaTypeDrama: {item(api.MediaTypeDrama, 7, 0)},
	}, 10)
	want := []string{"anime-5", "anime-3", "drama-7", "movie-9"}
	for i, it := range got {
		if s := fmt.Sprintf("%s-%d", it.mediaType, it.id); s != want[i] {
			t.Fatalf("第 %d 条期望 %s, 实际 %s (完整: %v)", i, want[i], s, keysOf(got))
		}
	}
}

// ⭐ 时间优先于类型: 新入库的电影必须排在旧动漫前面 —— 否则就不是"最新入库"了。
// (阳性对照: 上一条若是"只按类型排"骗过的, 这条会红)
func Test混排_入库时间优先于类型顺序(t *testing.T) {
	got, _ := mergeMixed(map[api.MediaType][]mixedItem{
		api.MediaTypeAnime: {item(api.MediaTypeAnime, 1, 10)},
		api.MediaTypeMovie: {item(api.MediaTypeMovie, 2, 20)},
	}, 10)
	if got[0].mediaType != api.MediaTypeMovie {
		t.Fatalf("更新的电影应排第一, 实际 %v", keysOf(got))
	}
}

func Test混排_只取前limit条并报告各类消费数(t *testing.T) {
	_, consumed := mergeMixed(map[api.MediaType][]mixedItem{
		api.MediaTypeAnime: {item(api.MediaTypeAnime, 1, 30), item(api.MediaTypeAnime, 2, 10)},
		api.MediaTypeMovie: {item(api.MediaTypeMovie, 3, 20), item(api.MediaTypeMovie, 4, 5)},
	}, 3)
	if consumed[api.MediaTypeAnime] != 2 || consumed[api.MediaTypeMovie] != 1 {
		t.Fatalf("期望 anime=2 movie=1, 实际 %v", consumed)
	}
}

// ⚠️ offset 一般不是页大小的整数倍, 而下游只认 page 制 —— 窗口算错就是跳行。
func Test混排_翻页窗口换算(t *testing.T) {
	cases := []struct {
		offset, n int
		page      int32
		skip      int
		next      bool
	}{
		{0, 20, 1, 0, false},
		{20, 20, 2, 0, false},
		{7, 20, 1, 7, true},  // 从第 7 条起: 第 1 页跳 7 条, 还要第 2 页补齐
		{27, 20, 2, 7, true}, // 从第 27 条起: 第 2 页跳 7 条, 还要第 3 页
	}
	for _, c := range cases {
		p, s, nx := mixedWindow(c.offset, c.n)
		if p != c.page || s != c.skip || nx != c.next {
			t.Errorf("mixedWindow(%d,%d) = (%d,%d,%v), 期望 (%d,%d,%v)", c.offset, c.n, p, s, nx, c.page, c.skip, c.next)
		}
	}
}

// ⭐⭐⭐ 端到端性质: 连续翻页拼起来【恰好等于】全量按全序排好的结果 —— 不重复、不漏、不乱。
//
// 这条用纯函数模拟"下游按页返回"的全过程 (窗口 → 归并 → 推进偏移), 覆盖了
// 各类消费不均、偏移不整除、同刻行跨类、某类先见底这几种最容易出错的情况。
func Test混排_连续翻页不重复不漏行(t *testing.T) {
	// 三类数据: 故意让大量行同刻 (minutes 取模), 且数量不一 (动漫先见底之外的类)
	db := map[api.MediaType][]mixedItem{}
	for i := 1; i <= 23; i++ {
		db[api.MediaTypeAnime] = append(db[api.MediaTypeAnime], item(api.MediaTypeAnime, int64(i), i%4))
	}
	for i := 1; i <= 9; i++ {
		db[api.MediaTypeDrama] = append(db[api.MediaTypeDrama], item(api.MediaTypeDrama, int64(100+i), i%3))
	}
	for i := 1; i <= 31; i++ {
		db[api.MediaTypeMovie] = append(db[api.MediaTypeMovie], item(api.MediaTypeMovie, int64(200+i), i%5))
	}
	// 每类内部按下游的排序 (created_at DESC, id DESC) 排好 —— 与真实 ListByOrder 一致
	var want []mixedItem
	for mt := range db {
		sort.Slice(db[mt], func(i, j int) bool {
			a, b := db[mt][i], db[mt][j]
			if !a.createdAt.Equal(b.createdAt) {
				return a.createdAt.After(b.createdAt)
			}
			return a.id > b.id
		})
		want = append(want, db[mt]...)
	}
	sort.SliceStable(want, func(i, j int) bool { return mixedLess(want[i], want[j]) })

	// 模拟下游的 page 制取数
	fetchPage := func(mt api.MediaType, page int32, size int) []mixedItem {
		start := int(page-1) * size
		if start >= len(db[mt]) {
			return nil
		}
		end := min(start+size, len(db[mt]))
		return db[mt][start:end]
	}
	window := func(mt api.MediaType, offset, n int) []mixedItem {
		page, skip, needNext := mixedWindow(offset, n)
		items := append([]mixedItem{}, fetchPage(mt, page, n)...)
		if needNext && len(items) == n {
			items = append(items, fetchPage(mt, page+1, n)...)
		}
		if skip >= len(items) {
			return nil
		}
		items = items[skip:]
		return items[:min(len(items), n)]
	}

	for _, limit := range []int{1, 7, 20, 50} {
		offsets := map[api.MediaType]int{}
		var got []mixedItem
		for pageNo := 0; pageNo < 200; pageNo++ {
			cand := map[api.MediaType][]mixedItem{}
			for mt := range db {
				cand[mt] = window(mt, offsets[mt], limit)
			}
			taken, consumed := mergeMixed(cand, limit)
			got = append(got, taken...)
			if len(taken) < limit {
				break
			}
			// 经过游标编解码往返, 确保状态真的能装进游标
			for mt, n := range consumed {
				offsets[mt] += n
			}
			s := encodeMixedCursor(offsets)
			offsets = decodeMixedCursor(&s)
		}
		if len(got) != len(want) {
			t.Fatalf("limit=%d: 翻完共 %d 条, 全量 %d 条 (重复或漏行)", limit, len(got), len(want))
		}
		for i := range want {
			if got[i].mediaType != want[i].mediaType || got[i].id != want[i].id {
				t.Fatalf("limit=%d 第 %d 条: 期望 %s-%d, 实际 %s-%d", limit, i,
					want[i].mediaType, want[i].id, got[i].mediaType, got[i].id)
			}
		}
	}
}

func Test混排_类型校验去重并按固定顺序(t *testing.T) {
	got, err := normalizeMixedTypes([]api.MediaType{api.MediaTypeMovie, api.MediaTypeAnime, api.MediaTypeMovie})
	if err != nil || len(got) != 2 || got[0] != api.MediaTypeAnime || got[1] != api.MediaTypeMovie {
		t.Fatalf("期望 [anime movie], 实际 %v / %v", got, err)
	}
	for _, bad := range []api.MediaType{api.MediaTypeAlbum, api.MediaTypeVoice, api.MediaTypeSong} {
		if _, err := normalizeMixedTypes([]api.MediaType{api.MediaTypeAnime, bad}); err == nil {
			t.Errorf("%s 不该被接受 (它的'最新'不是按入库时间)", bad)
		}
	}
	if _, err := normalizeMixedTypes(nil); err == nil {
		t.Error("空 types 应被拒")
	}
}

// ⛔⛔ 门禁在取数之前, 且任何一类不过就整个 403 —— media 为 nil 时不 panic 本身就是证据。
func Test混排_含成人类型而无权限时整体403(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background()) // 登录但无 content:adult
	_, err := h.ListRecentMixed(ctx, api.ListRecentMixedRequestObject{
		Params: api.ListRecentMixedParams{Types: []api.MediaType{api.MediaTypeAnime, api.MediaTypeAv}},
	})
	if got := code(t, err); got != connect.CodePermissionDenied {
		t.Fatalf("期望 permission_denied, 实际 %s", got)
	}
}

func Test混排_非法类型返回400(t *testing.T) {
	h := &Handler{}
	_, err := h.ListRecentMixed(context.Background(), api.ListRecentMixedRequestObject{
		Params: api.ListRecentMixedParams{Types: []api.MediaType{api.MediaTypeAlbum}},
	})
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("期望 invalid_argument, 实际 %s", got)
	}
}

// ⚠️ 坏游标退回第一页, ⛔ 不报错 (与其他端点一致)。
func Test混排_坏游标退回第一页(t *testing.T) {
	for _, c := range []string{"", "!!!", "e30", "bm90LWpzb24"} {
		if got := decodeMixedCursor(&c); len(got) != 0 {
			t.Errorf("游标 %q 应解成空偏移, 实际 %v", c, got)
		}
	}
	s := encodeMixedCursor(map[api.MediaType]int{api.MediaTypeAnime: 12, api.MediaTypeMovie: 8})
	got := decodeMixedCursor(&s)
	if got[api.MediaTypeAnime] != 12 || got[api.MediaTypeMovie] != 8 {
		t.Fatalf("游标往返失败: %v", got)
	}
}

func keysOf(items []mixedItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = fmt.Sprintf("%s-%d", it.mediaType, it.id)
	}
	return out
}
