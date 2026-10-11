package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	"github.com/bukahou/geass/gen/media/music/v1/musicv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// fakeMusicClient 只覆盖 ListAlbumsByOrder, 其余靠嵌入接口。
//
// ⭐ 这个 fake 本身就是断言的一部分: Handler 里【没有】Album (旧表) 客户端,
// 谁把 albumCandidates 改回读旧表, 这里就会空指针崩 —— ⛔ 而不是安静地跑过去。
type fakeMusicClient struct {
	musicv1connect.MusicServiceClient
	page  *musicv1.AlbumPage
	calls []int32 // 记录每次请求的 page, 用来证明"取第 idx 条"是靠分页而不是全量拉回来自己数
}

func (f *fakeMusicClient) ListAlbumsByOrder(_ context.Context, req *connect.Request[musicv1.ListAlbumsByOrderRequest]) (*connect.Response[musicv1.ListAlbumsByOrderResponse], error) {
	f.calls = append(f.calls, req.Msg.GetPage())
	return connect.NewResponse(&musicv1.ListAlbumsByOrderResponse{Page: f.page}), nil
}

// ⭐⭐ 这条钉的是一个【会 404 且零报错】的缺口。
//
// 2026-09-16 音乐切新表时, 详情 / 片库 / 搜索都改了, 差一点漏掉"今天一张"——
// 而新旧表的 id 空间【不同】(旧 74 张 / 新 122 张)。一边给旧 id、一边按新 id 查,
// 结果是案头推了一张卡, 点进去 404 或者张冠李戴, 没有任何异常日志。
// ⇒ 这里断言卡片 id 确实来自新表那一路。
func Test今天一张_专辑候选走新表(t *testing.T) {
	fake := &fakeMusicClient{page: &musicv1.AlbumPage{
		Total: 122,
		Items: []*musicv1.Album{{
			Id: 863, Title: "揽仙歌", ArtistDisplay: "许嵩", PrimaryArtistName: "许嵩",
			AlbumType: "single", ReleaseDate: "2025-04-14", DatePrecision: "day",
		}},
	}}
	h := &Handler{media: &client.MediaClients{Music: fake}}

	cands := h.albumCandidates()
	if len(cands) != 1 || cands[0].typ != api.MediaTypeAlbum {
		t.Fatalf("右格候选池应只有专辑一项, 实际 %+v", cands)
	}

	total, err := cands[0].count(context.Background())
	if err != nil || total != 122 {
		t.Fatalf("总数应取自新表 (122), 实际 %d err=%v", total, err)
	}

	card, ok, err := cands[0].pick(context.Background(), 4)
	if err != nil || !ok {
		t.Fatalf("取第 5 张失败: ok=%v err=%v", ok, err)
	}
	if card.MediaId != 863 {
		t.Errorf("卡片 id 应来自新表 (863), 实际 %d —— 给了旧表 id 就会点进去 404", card.MediaId)
	}
	if card.MediaType != api.MediaTypeAlbum {
		t.Errorf("类型应为 album, 实际 %s", card.MediaType)
	}
	// ⭐ 新表的卡片才有 albumType; 旧表那一路给不出这个字段 ⇒ 它同时是"确实走了新表"的证据。
	if card.AlbumType == nil || string(*card.AlbumType) != "single" {
		t.Errorf("应带专辑类型 single, 实际 %v", card.AlbumType)
	}

	// ⚠️ 取第 idx 条要靠【分页】(page=idx+1, pageSize=1), ⛔ 不是把 122 张全拉回来自己数。
	if len(fake.calls) != 2 || fake.calls[1] != 5 {
		t.Errorf("应按 page=idx+1 取单条, 实际请求的页码序列 %v", fake.calls)
	}
}
