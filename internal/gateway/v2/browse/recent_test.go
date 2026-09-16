package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

func recentReq(mt api.MediaType) api.ListRecentByTypeRequestObject {
	return api.ListRecentByTypeRequestObject{MediaType: mt}
}

// ⛔ 门禁必须在取数之前 —— media 为 nil 时不 panic 本身就是证据。
func Test最新入库_无权者取成人类型被拒(t *testing.T) {
	h := &Handler{}
	for _, mt := range []api.MediaType{
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip,
	} {
		ctx := shared.WithPermissionSet(context.Background()) // 登录但无 content:adult
		_, err := h.ListRecentByType(ctx, recentReq(mt))
		if got := code(t, err); got != connect.CodePermissionDenied {
			t.Fatalf("%s: 期望 permission_denied, 实际 %s", mt, got)
		}
	}
}

// ⭐⭐ voice / song 必须被【明确拒绝】, ⛔ 不能返回空列表。
//
// 音声走 /browse/voice, 那里是系列聚合 + 组内集号正序; 纯入库倒序会把 9 个系列里的
// 8 个整个倒过来 —— 那正是 2026-09-16 刚修掉的问题。同一类型不该有两种顺序。
// ⚠️ 空列表会让客户端以为"这一类确实没有作品", 而实际是它走错了端点。
func Test最新入库_音声与歌曲被拒而不是空列表(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	for _, mt := range []api.MediaType{api.MediaTypeVoice, api.MediaTypeSong} {
		cards, err := h.fetchRecent(ctx, mt, 1, 20)
		if err == nil {
			t.Fatalf("%s 应被拒绝, 实际返回了 %d 条", mt, len(cards))
		}
		if got := code(t, err); got != connect.CodeInvalidArgument {
			t.Fatalf("%s: 期望 invalid_argument, 实际 %s", mt, got)
		}
	}
}

// ⭐ 八类必须【全部】有落点 —— 漏掉一类的症状是客户端点"全部"进去拿到 400,
// 而那看起来像"这个类型坏了"。
//
// ⚠️ 判据用"不是 invalid_argument": media 为 nil 时真正取数会 panic,
// 所以这里只能证明【路由表里有这一条】—— 但那正是容易漏的东西。
func Test最新入库_八类全部有落点(t *testing.T) {
	supported := []api.MediaType{
		api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum,
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip,
	}
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	for _, mt := range supported {
		func() {
			// 取数会因 media==nil 而 panic, 那说明【走进了这一类的分支】= 有落点。
			defer func() { _ = recover() }()
			if _, err := h.fetchRecent(ctx, mt, 1, 20); err != nil {
				if code(t, err) == connect.CodeInvalidArgument {
					t.Errorf("%s 没有落点 —— 路由表里漏了这一类", mt)
				}
			}
		}()
	}
	// 阳性对照: 一个不存在的类型必须落到 400, 否则上面的循环等于没断言。
	if _, err := h.fetchRecent(ctx, api.MediaType("nope"), 1, 20); code(t, err) != connect.CodeInvalidArgument {
		t.Fatal("对照失败: 未知类型没有返回 invalid_argument, 上面那条断言不算数")
	}
}
