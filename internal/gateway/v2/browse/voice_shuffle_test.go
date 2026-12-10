package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// fakeVoiceShuffle 记下送到下游的请求, 回固定的一页。
type fakeVoiceShuffle struct {
	voicev1connect.VoiceServiceClient
	req  *voicev1.ShuffleRequest
	next string
}

func (f *fakeVoiceShuffle) Shuffle(_ context.Context, r *connect.Request[voicev1.ShuffleRequest]) (*connect.Response[voicev1.ShuffleResponse], error) {
	f.req = r.Msg
	return connect.NewResponse(&voicev1.ShuffleResponse{
		Items:      []*voicev1.Voice{{Id: 12, Series: "性感妈妈", EpisodeNo: 4, VoiceType: "hanmai"}, {Id: 13, Series: "性感妈妈", VoiceType: "hanmai"}},
		NextCursor: f.next, Seed: "s1",
	}), nil
}

// ⛔ 门禁在取数之前 (media 为 nil 时不 panic 本身就是证据)。
func Test音声随机播放_无权者被拒(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background())
	_, err := (&Handler{}).ShuffleVoice(ctx, api.ShuffleVoiceRequestObject{Params: api.ShuffleVoiceParams{VoiceType: api.VoiceTypeHanmai}})
	if code(t, err) != connect.CodePermissionDenied {
		t.Fatalf("无权者应 403, 实际 %v", err)
	}
}

// 网关只转发: 类型 / seed / cursor / limit (按契约收口) 原样送下游; 卡片顺序照下游, 没有下一页时省略 nextCursor。
func Test音声随机播放_原样转发(t *testing.T) {
	v := &fakeVoiceShuffle{next: "c2"}
	h := &Handler{media: &client.MediaClients{Voice: v}}
	seed, cursor, limit := "s1", "c1", 500
	resp, err := h.ShuffleVoice(adultCtx(), api.ShuffleVoiceRequestObject{Params: api.ShuffleVoiceParams{
		VoiceType: api.VoiceTypeHanmai, Seed: &seed, Cursor: &cursor, Limit: &limit}})
	if err != nil {
		t.Fatal(err)
	}
	if v.req.GetVoiceType() != "hanmai" || v.req.Seed == nil || v.req.GetSeed() != "s1" || v.req.GetCursor() != "c1" || v.req.GetLimit() != 50 {
		t.Fatalf("下游应收到 hanmai / s1 / c1 / 50 (limit 按契约上限), 实际 %+v", v.req)
	}
	page := resp.(api.ShuffleVoice200JSONResponse)
	if len(page.Items) != 2 || page.Items[0].MediaId != 12 || page.Items[1].MediaId != 13 || page.Seed != "s1" ||
		page.NextCursor == nil || *page.NextCursor != "c2" {
		t.Fatalf("响应应照下游的顺序与游标, 实际 %+v", page)
	}
	if page.Items[0].EpisodeNo == nil || *page.Items[0].EpisodeNo != 4 || page.Items[0].VoiceType == nil {
		t.Fatalf("卡片应与 /browse/voice 同一种 (带集号与类型), 实际 %+v", page.Items[0])
	}

	// 不传 seed / cursor: seed 不出现在下游请求里 (由下游生成), 没有下一页时省略 nextCursor
	v.next = ""
	resp, err = h.ShuffleVoice(adultCtx(), api.ShuffleVoiceRequestObject{Params: api.ShuffleVoiceParams{VoiceType: api.VoiceTypeAudioDrama}})
	if err != nil {
		t.Fatal(err)
	}
	if v.req.Seed != nil || v.req.GetCursor() != "" || v.req.GetLimit() != 20 || v.req.GetVoiceType() != "audio_drama" {
		t.Fatalf("不传时 seed 应缺省、limit 取 20, 实际 %+v", v.req)
	}
	if resp.(api.ShuffleVoice200JSONResponse).NextCursor != nil {
		t.Fatal("没有下一页时应省略 nextCursor")
	}
}
