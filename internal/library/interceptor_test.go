package library

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	"github.com/bukahou/geass/pkg/binuuid"
)

// recordingFavs 记下它被调用时 ctx 里【有没有】调用者 id。
type recordingFavs struct{ sawCaller string }

func (r *recordingFavs) ListFavorites(ctx context.Context, _ int) ([]MediaRef, error) {
	r.sawCaller = CallerID(ctx)
	return []MediaRef{{MediaType: "anime", MediaID: 1}}, nil
}

// stubSvc 只实现本测试用到的那条路径, 其余 panic ——
// ⛔ 让"测试悄悄走到没预期的方法上"变成显式失败。
type stubSvc struct {
	Service
	favs *recordingFavs
	repo Repository
}

func (s *stubSvc) GetCollection(ctx context.Context, u binuuid.ID, id int64, types []string, page, size int) (*CollectionView, []MediaRef, int64, error) {
	return NewLibraryService(s.repo, nil, nil, s.favs).GetCollection(ctx, u, id, types, page, size)
}

// ⭐⭐ 这条测试复现的是 2026-09-10 的一个 HTTP 500:
// GET /me/collections/-1 (内置片单"我的收藏") 需要转调 favorite 服务,
// 而当时【只有 2 个 handler】把调用者 id 放进了 ctx, GetCollection 不在其中
// ⇒ 下游拿不到身份, 返回 Unauthenticated, 被错误映射吞成 500。
//
// ⚠️ 它必须走【真实的 Connect handler】而不是直接调 API 方法 ——
// 因为身份注入现在发生在拦截器里, 直接调方法就绕过了要测的那一层。
func Test内置收藏片单_经完整栈能拿到调用者身份(t *testing.T) {
	favs := &recordingFavs{}
	repo := newRepo()
	api := NewLibraryAPI(&stubSvc{favs: favs, repo: repo}, nil)

	// ⭐ 走【生产同一个构造函数】—— ⛔ 不要在测试里自己 new 一个带拦截器的 handler,
	// 那样验证的是"拦截器逻辑对不对", 而不是"生产有没有装上它"。
	path, h := NewLibraryHandler(api)
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	const uid = "01a06f96-1dd6-7209-baa8-7b608578bba1"
	client := libraryv1connect.NewLibraryServiceClient(srv.Client(), srv.URL)
	req := connect.NewRequest(&libraryv1.GetCollectionRequest{
		Id: AutoIDFavorites, Page: 1, PageSize: 10,
	})
	req.Header().Set(MetadataKeyUserID, uid)

	resp, err := client.GetCollection(context.Background(), req)
	if err != nil {
		t.Fatalf("内置收藏片单应能打开, 实际 %v", err)
	}
	if resp.Msg.GetCollection().GetAutoKey() != AutoFavorites {
		t.Fatalf("应返回 favorites 内置片单, 实际 %+v", resp.Msg.GetCollection())
	}
	// ⭐ 核心断言: 下游【确实收到了】调用者身份。
	// ⛔ 只断言"没报错"是不够的 —— 假的 FavoriteSource 不检查身份也会成功,
	// 那样这条测试在 bug 回归时仍然会绿。
	if favs.sawCaller != uid {
		t.Fatalf("转调 favorite 时应带上调用者 id %q, 实际 %q —— 这正是那个 500 的成因",
			uid, favs.sawCaller)
	}
}

// 对照: 没有拦截器时, 下游拿不到身份 —— 证明上面那条测的是拦截器本身,
// ⛔ 而不是"碰巧 ctx 里有值"。
func Test没有拦截器时下游拿不到身份(t *testing.T) {
	favs := &recordingFavs{}
	api := NewLibraryAPI(&stubSvc{favs: favs, repo: newRepo()}, nil)

	path, h := libraryv1connect.NewLibraryServiceHandler(api) // ⛔ 故意不装拦截器
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := libraryv1connect.NewLibraryServiceClient(srv.Client(), srv.URL)
	req := connect.NewRequest(&libraryv1.GetCollectionRequest{Id: AutoIDFavorites, Page: 1, PageSize: 10})
	req.Header().Set(MetadataKeyUserID, "01a06f96-1dd6-7209-baa8-7b608578bba1")
	if _, err := client.GetCollection(context.Background(), req); err != nil {
		t.Fatalf("本对照只关心身份透传, 不该在别处失败: %v", err)
	}
	if favs.sawCaller != "" {
		t.Fatal("对照失败: 没装拦截器却拿到了身份 —— 说明上面那条测试证明不了拦截器的作用")
	}
	_ = strings.TrimSpace("")
}
