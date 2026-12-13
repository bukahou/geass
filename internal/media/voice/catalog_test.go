package voice

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/bukahou/geass/internal/media/shared"
)

func TestBuildCatalog_成系列看全部类型_作者拆开_标签升序(t *testing.T) {
	// 「混合」系列: 第 1 集是喊麦、第 2 集是音声 —— 成系列按两集都算, 只挑音声时第 2 集仍是「系列里的」。
	eps := []SeriesEpisode{
		{ID: 1, Series: "混合", EpisodeNo: 1, VoiceType: "hanmai", Author: "千媚"},
		{ID: 2, Series: "混合", EpisodeNo: 2, VoiceType: "audio_drama", Author: "千媚、小烟", DurationSec: 1200, CreatedUnix: 100},
		{ID: 3, Series: "一集系列", EpisodeNo: 1, VoiceType: "audio_drama"},
		{ID: 4, VoiceType: "audio_drama", Author: " 小烟 "},
		// 别家的同名系列是另一组, 只有一集 ⇒ 单篇
		{ID: 5, Studio: "步非烟", Series: "混合", EpisodeNo: 1, VoiceType: "audio_drama"},
	}
	pairs := []TagPair{{VoiceID: 2, TagID: 9}, {VoiceID: 2, TagID: 3}, {VoiceID: 4, TagID: 3}}
	got := buildCatalog(eps, pairs, "audio_drama")
	want := []CatalogEntry{
		{ID: 2, DurationSec: 1200, CreatedUnix: 100, Authors: []string{"千媚", "小烟"}, TagIDs: []int64{3, 9}, InSeries: true},
		{ID: 3},
		{ID: 4, Authors: []string{"小烟"}, TagIDs: []int64{3}},
		{ID: 5},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("素材不对:\n got  %+v\n want %+v", got, want)
	}
	if h := buildCatalog(eps, nil, "hanmai"); len(h) != 1 || h[0].ID != 1 || !h[0].InSeries {
		t.Fatalf("喊麦这一类应只有 1 且是系列里的, 实际 %+v", h)
	}
}

func TestListCatalog_没给类型报参数错误(t *testing.T) {
	svc := NewService(&fakeShuffleRepo{}, shared.NewURLBuilder("https://cdn.example.invalid"))
	if _, err := svc.ListCatalog(context.Background(), ""); !errors.Is(err, ErrCatalogVoiceType) {
		t.Fatalf("应报 ErrCatalogVoiceType, 实际 %v", err)
	}
}

func TestDB_组合筛选素材(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, filterFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	ctx := context.Background()

	got, err := svc.ListCatalog(ctx, "audio_drama")
	if err != nil {
		t.Fatal(err)
	}
	want := []CatalogEntry{
		{ID: 104, Authors: []string{"千媚", "小烟"}, TagIDs: []int64{7}},
		{ID: 105, Authors: []string{"千媚"}, TagIDs: []int64{7, 8}, InSeries: true},
		{ID: 106, Authors: []string{"小烟"}, TagIDs: []int64{7}, InSeries: true},
		{ID: 107, Authors: []string{"小烟儿"}, TagIDs: []int64{7, 8}},
	}
	for i := range got {
		if got[i].DurationSec != 60 || got[i].CreatedUnix <= 0 {
			t.Fatalf("%d: 时长 / 入库时刻没读出来: %+v", got[i].ID, got[i])
		}
		got[i].DurationSec, got[i].CreatedUnix = 0, 0
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("音声素材不对:\n got  %+v\n want %+v", got, want)
	}

	h, err := svc.ListCatalog(ctx, "hanmai")
	if err != nil {
		t.Fatal(err)
	}
	inSeries := map[int64]bool{}
	for _, e := range h {
		inSeries[e.ID] = e.InSeries
	}
	if !reflect.DeepEqual(inSeries, map[int64]bool{101: true, 102: true, 103: false, 108: false}) {
		t.Fatalf("喊麦的系列判定不对: %v", inSeries)
	}
	if none, err := svc.ListCatalog(ctx, "nope"); err != nil || len(none) != 0 {
		t.Fatalf("不存在的类型应空列表, 实际 %v %v", none, err)
	}
}
