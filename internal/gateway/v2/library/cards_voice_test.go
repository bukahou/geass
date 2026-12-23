package library

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

type fakeVoiceByIDs struct {
	voicev1connect.VoiceServiceClient
}

func (fakeVoiceByIDs) ListByIDs(_ context.Context, r *connect.Request[voicev1.ListByIDsRequest]) (*connect.Response[voicev1.ListByIDsResponse], error) {
	out := []*voicev1.Voice{}
	for _, id := range r.Msg.GetIds() {
		out = append(out, &voicev1.Voice{Id: id, Title: "第一夜", Author: "小烟", DurationSec: 1834})
	}
	return connect.NewResponse(&voicev1.ListByIDsResponse{Items: out}), nil
}

// ⭐ 片单 / 在追里的音声坐标补成音声卡 (与浏览卡片同一个 CardFromVoice), 顺序按输入。
// 以前这里没有 voice 的分支: 音声成员被当成"取不到"跳过, 片单里静默少一项。
// 阳性对照: 同一批里的动漫照常补卡 (不是整批失败)。
func Test片单卡片_音声补成音声卡(t *testing.T) {
	h := NewHandler(nil, &client.MediaClients{Anime: fakeAnimeByIDs{}, Voice: fakeVoiceByIDs{}})
	cards, _, err := h.cardsByRef(context.Background(), []*libraryv1.MediaRef{
		{MediaType: "voice", MediaId: 604},
		{MediaType: "anime", MediaId: 3},
	})
	if err != nil || len(cards) != 2 {
		t.Fatalf("应补出 2 张卡, 实际 %d 张: %+v (%v)", len(cards), cards, err)
	}
	v := cards[0]
	if v.MediaType != api.MediaTypeVoice || v.MediaId != 604 || v.Title != "第一夜" || v.CoverUrl != "" ||
		v.Author == nil || *v.Author != "小烟" || v.DurationSeconds == nil || *v.DurationSeconds != 1834 {
		t.Fatalf("音声卡不对: %+v", v)
	}
	if cards[1].MediaType != api.MediaTypeAnime || cards[1].Title != "动漫三号" {
		t.Fatalf("对照: 动漫卡不对: %+v", cards[1])
	}
}
