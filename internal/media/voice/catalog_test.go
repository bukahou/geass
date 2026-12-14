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

func TestBuildCatalogSeries_类型看第一集_含别的类型的集_与系列清单同序(t *testing.T) {
	// 已按 listEpisodeRows 的顺序 (出品方, 系列名, 集号) 排好。
	eps := []SeriesEpisode{
		{ID: 1, Series: "混合", EpisodeNo: 1, VoiceType: "hanmai", Author: "千媚"},
		{ID: 2, Series: "混合", EpisodeNo: 2, VoiceType: "audio_drama", Author: "千媚、小烟"},
		{ID: 7, Series: "三集", EpisodeNo: 1, VoiceType: "audio_drama", Author: "小烟"},
		{ID: 6, Series: "三集", EpisodeNo: 2, VoiceType: "audio_drama"},
		{ID: 5, Series: "三集", EpisodeNo: 0, VoiceType: "audio_drama"},
		{ID: 3, Series: "一集系列", EpisodeNo: 1, VoiceType: "audio_drama"},
		{ID: 4, VoiceType: "audio_drama"},
		{ID: 9, Studio: "步非烟", Series: "混合", EpisodeNo: 1, VoiceType: "audio_drama", Author: "步"},
		{ID: 8, Studio: "步非烟", Series: "混合", EpisodeNo: 2, VoiceType: "audio_drama"},
	}
	got := buildCatalogSeries(eps, "audio_drama")
	want := []CatalogSeries{
		{Name: "三集", Author: "小烟", EpisodeIDs: []int64{7, 6, 5}},
		{Name: "混合", Studio: "步非烟", Author: "步", EpisodeIDs: []int64{9, 8}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("音声的系列清单不对:\n got  %+v\n want %+v", got, want)
	}
	// 「混合」(无出品方) 第一集是喊麦 ⇒ 算喊麦的系列, 各集含音声那一集。
	if h := buildCatalogSeries(eps, "hanmai"); !reflect.DeepEqual(h, []CatalogSeries{{Name: "混合", Author: "千媚", EpisodeIDs: []int64{1, 2}}}) {
		t.Fatalf("喊麦的系列清单不对: %+v", h)
	}
	// 与系列清单 (ListSeries) 同一份: 个数、顺序、第一集都一致。
	sums := summarizeSeries(eps, SeriesFilter{VoiceType: "audio_drama"})
	if len(sums) != len(got) {
		t.Fatalf("与系列清单个数不一致: %d vs %d", len(sums), len(got))
	}
	for i := range sums {
		if sums[i].Series != got[i].Name || sums[i].Studio != got[i].Studio || sums[i].FirstEpisodeID != got[i].EpisodeIDs[0] ||
			sums[i].EpisodeCount != len(got[i].EpisodeIDs) {
			t.Fatalf("第 %d 项与系列清单不一致: %+v vs %+v", i, sums[i], got[i])
		}
	}
}

func TestListCatalog_没给类型报参数错误(t *testing.T) {
	// 仓储是空壳 (一调用就 panic): 没给类型必须在取数之前就报错。
	svc := NewService(struct{ Repository }{}, shared.NewURLBuilder("https://cdn.example.invalid"))
	if _, err := svc.ListCatalog(context.Background(), ""); !errors.Is(err, ErrCatalogVoiceType) {
		t.Fatalf("应报 ErrCatalogVoiceType, 实际 %v", err)
	}
}

func TestDB_组合筛选素材(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, filterFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	ctx := context.Background()

	cat, err := svc.ListCatalog(ctx, "audio_drama")
	if err != nil {
		t.Fatal(err)
	}
	got := cat.Entries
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

	if want := []CatalogSeries{{Name: "舅妈", Studio: "步非烟", Author: "千媚", EpisodeIDs: []int64{105, 106}}}; !reflect.DeepEqual(cat.Series, want) {
		t.Fatalf("音声的系列清单不对:\n got  %+v\n want %+v", cat.Series, want)
	}

	hc, err := svc.ListCatalog(ctx, "hanmai")
	if err != nil {
		t.Fatal(err)
	}
	h := hc.Entries
	if want := []CatalogSeries{{Name: "性感妈妈", Author: "千媚", EpisodeIDs: []int64{101, 102}}}; !reflect.DeepEqual(hc.Series, want) {
		t.Fatalf("喊麦的系列清单不对:\n got  %+v\n want %+v", hc.Series, want)
	}
	inSeries := map[int64]bool{}
	for _, e := range h {
		inSeries[e.ID] = e.InSeries
	}
	if !reflect.DeepEqual(inSeries, map[int64]bool{101: true, 102: true, 103: false, 108: false}) {
		t.Fatalf("喊麦的系列判定不对: %v", inSeries)
	}
	if none, err := svc.ListCatalog(ctx, "nope"); err != nil || len(none.Entries) != 0 || len(none.Series) != 0 {
		t.Fatalf("不存在的类型应空列表, 实际 %v %v", none, err)
	}
}
