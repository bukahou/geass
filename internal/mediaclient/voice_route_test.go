package mediaclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
)

// fakeVoice 只实现 ListByIDs: 按请求的 id 回同号的音声, 记下被问到的 id。
type fakeVoice struct {
	voicev1connect.UnimplementedVoiceServiceHandler
	asked *[]int64
}

func (f fakeVoice) ListByIDs(_ context.Context, req *connect.Request[voicev1.ListByIDsRequest]) (*connect.Response[voicev1.ListByIDsResponse], error) {
	*f.asked = append(*f.asked, req.Msg.GetIds()...)
	out := make([]*voicev1.Voice, 0, len(req.Msg.GetIds()))
	for _, id := range req.Msg.GetIds() {
		out = append(out, &voicev1.Voice{Id: id, Title: "音声", Author: "小烟", DurationSec: 600})
	}
	return connect.NewResponse(&voicev1.ListByIDsResponse{Items: out}), nil
}

// ⭐ 收藏 / 历史 / 日记里的音声按 voice 路由到 media 的 VoiceService.ListByIDs, 补回标题与卡片字段。
// (以前这里没有 voice 分支, 补全直接报「不支持的 mediaType」。)
func TestBatchGetByType_音声走VoiceService(t *testing.T) {
	var asked []int64
	mux := http.NewServeMux()
	mux.Handle(voicev1connect.NewVoiceServiceHandler(fakeVoice{asked: &asked}))
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true) // 客户端是 h2c
	srv.Start()
	t.Cleanup(srv.Close)

	got, err := NewMediaClient(srv.URL).BatchGetByType(context.Background(), "voice", []int64{604, 7})
	if err != nil {
		t.Fatalf("音声补全不该报错: %v", err)
	}
	if len(asked) != 2 || len(got) != 2 {
		t.Fatalf("应一次问 2 个 id 并补回 2 条, 实际问了 %v 补回 %d 条", asked, len(got))
	}
	if g := got[604]; g == nil || g.MediaType != "voice" || g.Title != "音声" || g.Meta.Author != "小烟" || g.Meta.DurationSeconds != 600 {
		t.Fatalf("604 号补回的内容不对: %+v", got[604])
	}
}
