package favorite

import (
	"reflect"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/bukahou/geass/internal/cardmeta"
	client "github.com/bukahou/geass/internal/mediaclient"
)

// ⭐ 作品补全的副标题字段 (cardmeta.Meta) 必须【一项不漏】地进 proto —— 漏一项不报错,
// 只是「我的」里的卡少一行字。夹具先用反射确认 Meta 每一项都填了值:
// 以后 Meta 加字段而这里没跟上, 这条先失败, ⛔ 不会因为夹具没覆盖而静默通过。
func Test补全转proto_副标题字段全部透传(t *testing.T) {
	completed := true
	meta := cardmeta.Meta{
		ReleaseDate:     timestamppb.New(time.Date(2019, 12, 16, 15, 0, 0, 0, time.UTC)),
		AddedAt:         timestamppb.New(time.Date(2026, 12, 7, 5, 36, 23, 0, time.UTC)),
		Rating:          7.4,
		TotalEpisodes:   64,
		IsCompleted:     &completed,
		DurationSeconds: 1500,
		Code:            "SSIS-936",
		WorkTitle:       "片名",
		Cast:            []string{"A", "B"},
		CastCount:       4,
		Maker:           "S1",
		Volume:          2,
		Series:          "系列",
		Author:          "小烟、小琳",
		EpisodeNo:       2,
		SeasonNo:        3,
		VoiceType:       "audio_drama",
		Description:     "简介",
	}
	rv := reflect.ValueOf(meta)
	for i := 0; i < rv.NumField(); i++ {
		if rv.Field(i).IsZero() {
			t.Fatalf("夹具漏填了 Meta.%s", rv.Type().Field(i).Name)
		}
	}

	got := mediaInfoToProto(&client.MediaInfo{ID: 810065, Title: "T", CoverURL: "c", MediaType: "anime", Meta: meta})
	back := cardmeta.Meta{
		ReleaseDate:     got.GetReleaseDate(),
		AddedAt:         got.GetAddedAt(),
		Rating:          got.GetRating(),
		TotalEpisodes:   got.GetTotalEpisodes(),
		IsCompleted:     got.IsCompleted,
		DurationSeconds: got.GetDurationSeconds(),
		Code:            got.GetCode(),
		WorkTitle:       got.GetWorkTitle(),
		Cast:            got.GetCast(),
		CastCount:       got.GetCastCount(),
		Maker:           got.GetMaker(),
		Volume:          got.GetVolume(),
		Series:          got.GetSeries(),
		Author:          got.GetAuthor(),
		EpisodeNo:       got.GetEpisodeNo(),
		SeasonNo:        got.GetSeasonNo(),
		VoiceType:       got.GetVoiceType(),
		Description:     got.GetDescription(),
	}
	// 逐项按值比较 (换成新对象也算透传); 反射遍历, Meta 新加的项也逃不掉。
	bv, mv := reflect.ValueOf(back), reflect.ValueOf(meta)
	for i := 0; i < mv.NumField(); i++ {
		name := mv.Type().Field(i).Name
		g, w := bv.Field(i).Interface(), mv.Field(i).Interface()
		if wm, ok := w.(proto.Message); ok {
			if !proto.Equal(g.(proto.Message), wm) {
				t.Errorf("Meta.%s 没有透传: 期望 %v, 实际 %v", name, w, g)
			}
			continue
		}
		if !reflect.DeepEqual(g, w) {
			t.Errorf("Meta.%s 没有透传: 期望 %v, 实际 %v", name, w, g)
		}
	}

	// 不给是否完结的类型 (如电影): proto 里也不设, 网关才不会输出 isCompleted。
	movie := mediaInfoToProto(&client.MediaInfo{ID: 1, MediaType: "movie", Meta: cardmeta.Meta{Rating: 8.6}})
	if movie.IsCompleted != nil {
		t.Fatalf("没有这一项时不应设 is_completed, 实际 %v", *movie.IsCompleted)
	}
}
