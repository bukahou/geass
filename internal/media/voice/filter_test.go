package voice

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"connectrpc.com/connect"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// ===== 全部音声: 作者 / 题材筛选 =====

// listOrderSQL 跑一遍 ListOrderBy, 取出列表那一条 SQL (绑定值已代入)。
func listOrderSQL(t *testing.T, f ListFilter) string {
	t.Helper()
	db, sqls := mediatest.CaptureSQL(t)
	if _, _, err := (&repository{db: db}).ListOrderBy(context.Background(), OrderByCreatedAt, f, 0, 20); err != nil {
		t.Fatal(err)
	}
	return mediatest.ListQuery(t, sqls())
}

// 作者条件与 ListByAuthor 同一个匹配 (按「、」拆开后整名), 题材条件与 ListByTags 同为 AND;
// 两者都能和类型 / 出品方 / 季 / 单篇叠在一起 (条件之间是 AND)。
func Test全部音声_作者与题材筛选可与其它条件组合(t *testing.T) {
	sql := listOrderSQL(t, ListFilter{
		VoiceType: "hanmai", SinglesOnly: true, Author: "千媚", TagIDs: []int64{120101, 120105},
		Scope: Scope{Studio: "步非烟", Season: 2},
	})
	for _, want := range []string{
		"CONCAT('、', voice.author, '、') LIKE '%、千媚、%'",
		"voice.id IN (SELECT voice_id FROM `voice_tags` WHERE tag_id IN (120101,120105) GROUP BY `voice_id` HAVING COUNT(DISTINCT tag_id) = 2)",
		"voice.voice_type = 'hanmai'",
		"voice.studio = '步非烟'",
		"voice.season = 2",
		"voice.series IS NULL OR voice.series = ''",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("SQL 缺 %q:\n%s", want, sql)
		}
	}
	// 排序不变: 仍是系列聚合 (阳性对照: 条件确实挂在同一条取数 SQL 上)
	if !strings.Contains(sql, "ORDER BY "+seriesGroupedOrder) {
		t.Fatalf("加了筛选后排序应不变:\n%s", sql)
	}
}

// 不传作者 / 题材 = 不加任何条件 (老调用方逐条等价)。
func Test全部音声_不传作者与题材时不加条件(t *testing.T) {
	sql := listOrderSQL(t, ListFilter{})
	for _, absent := range []string{"voice.author", "voice_tags"} {
		if strings.Contains(sql, absent) {
			t.Errorf("零值筛选不该出现 %q:\n%s", absent, sql)
		}
	}
	// 阳性对照: 只给作者时作者条件在, 题材条件不在
	if sql := listOrderSQL(t, ListFilter{Author: "小烟"}); !strings.Contains(sql, "'%、小烟、%'") || strings.Contains(sql, "voice_tags") {
		t.Fatalf("只给作者时应只有作者条件:\n%s", sql)
	}
}

// fakeFilterRepo 记下 service 交给仓储的过滤条件。
type fakeFilterRepo struct {
	Repository
	order      ListFilter
	facetDim   shared.FacetDim
	facetType  string
	facetCalls int
	works      []shared.FacetWork
	eps        []SeriesEpisode
}

func (f *fakeFilterRepo) ListOrderBy(_ context.Context, _ OrderField, lf ListFilter, _, _ int) ([]*Voice, int64, error) {
	f.order = lf
	return nil, 0, nil
}

func (f *fakeFilterRepo) ListFacetWorks(_ context.Context, dim shared.FacetDim, voiceType string) ([]shared.FacetWork, error) {
	f.facetCalls++
	f.facetDim, f.facetType = dim, voiceType
	return f.works, nil
}

func (f *fakeFilterRepo) ListSeriesEpisodes(context.Context) ([]SeriesEpisode, error) {
	return f.eps, nil
}

func (f *fakeFilterRepo) ListStudioSeasonCounts(context.Context) ([]StudioSeasonCount, error) {
	return nil, nil
}

// RPC 的 author_name / tag_ids 原样进到仓储的过滤条件。
func Test全部音声_RPC的作者与题材交给仓储(t *testing.T) {
	repo := &fakeFilterRepo{}
	_, err := NewAPI(&service{repo: repo}).ListByOrder(context.Background(), connect.NewRequest(&voicev1.ListByOrderRequest{
		AuthorName: "千媚", TagIds: []int64{3, 5}, VoiceType: "hanmai", SinglesOnly: true}))
	if err != nil {
		t.Fatal(err)
	}
	want := ListFilter{VoiceType: "hanmai", SinglesOnly: true, Author: "千媚", TagIDs: []int64{3, 5}}
	if !reflect.DeepEqual(repo.order, want) {
		t.Fatalf("仓储收到的过滤条件不符\ngot  %+v\nwant %+v", repo.order, want)
	}
}

// ===== 系列清单: 按作者筛 =====

// 系列里任一集的作者 (按「、」拆开, 整名) 含这位就算; 「小烟」不命中「小烟儿」。
// 能与类型叠加: 千媚既有喊麦系列也有音声系列, 选喊麦只留喊麦那一部。
func Test系列清单_按作者筛任一集含即算(t *testing.T) {
	eps := []SeriesEpisode{ // 已按 (出品方, 系列名, 集号, id) 排好
		{ID: 1, Series: "A", EpisodeNo: 1, Author: "点心", VoiceType: "audio_drama"},
		{ID: 2, Series: "A", EpisodeNo: 2, Author: "小烟、点心", VoiceType: "audio_drama"}, // 第二集才有小烟
		{ID: 11, Series: "B", EpisodeNo: 1, Author: "小烟儿", VoiceType: "audio_drama"},
		{ID: 12, Series: "B", EpisodeNo: 2, Author: "小烟儿", VoiceType: "audio_drama"},
		{ID: 21, Series: "性感妈妈", EpisodeNo: 1, Author: "千媚", VoiceType: "hanmai"},
		{ID: 22, Series: "性感妈妈", EpisodeNo: 2, Author: "千媚", VoiceType: "hanmai"},
		{ID: 31, Studio: "步非烟", Series: "C", EpisodeNo: 1, Author: "千媚、小烟", VoiceType: "audio_drama"},
		{ID: 32, Studio: "步非烟", Series: "C", EpisodeNo: 2, Author: "小烟", VoiceType: "audio_drama"},
		{ID: 41, Series: "只一集", EpisodeNo: 1, Author: "千媚", VoiceType: "hanmai"}, // 不成系列
	}
	names := func(f SeriesFilter) string {
		var out []string
		for _, x := range summarizeSeries(eps, f) {
			out = append(out, x.Series)
		}
		return strings.Join(out, ",")
	}
	for _, c := range []struct {
		f    SeriesFilter
		want string
	}{
		{SeriesFilter{Author: "小烟"}, "A,C"},
		{SeriesFilter{Author: "千媚"}, "C,性感妈妈"},
		{SeriesFilter{Author: "千媚", VoiceType: "hanmai"}, "性感妈妈"},
		{SeriesFilter{Author: "千媚", VoiceType: "audio_drama"}, "C"},
		{SeriesFilter{Author: "千媚", Scope: Scope{Studio: "步非烟"}}, "C"},
		{SeriesFilter{Author: "没有这个人"}, ""},
		{SeriesFilter{}, "A,B,C,性感妈妈"}, // 不传 = 不过滤 (阳性对照)
	} {
		if got := names(c.f); got != c.want {
			t.Errorf("筛选 %+v: got %q want %q", c.f, got, c.want)
		}
	}
	// 系列卡片上的作者仍是第一集的
	if s := summarizeSeries(eps, SeriesFilter{Author: "小烟"}); len(s) == 0 || s[0].Series != "A" || s[0].Author != "点心" {
		t.Fatalf("按作者筛后系列的 author 仍应是第一集的作者串, 实际 %+v", s)
	}
}

// RPC 的 author_name 原样进到系列过滤。
func Test系列清单_RPC的作者交给归组(t *testing.T) {
	repo := &fakeFilterRepo{eps: []SeriesEpisode{
		{ID: 1, Series: "A", EpisodeNo: 1, Author: "点心"}, {ID: 2, Series: "A", EpisodeNo: 2, Author: "点心"},
		{ID: 3, Series: "B", EpisodeNo: 1, Author: "小烟"}, {ID: 4, Series: "B", EpisodeNo: 2, Author: "小烟"},
	}}
	resp, err := NewAPI(&service{repo: repo}).ListSeries(context.Background(), connect.NewRequest(&voicev1.ListSeriesRequest{AuthorName: "小烟"}))
	if err != nil {
		t.Fatal(err)
	}
	if items := resp.Msg.GetItems(); len(items) != 1 || items[0].GetSeries() != "B" {
		t.Fatalf("应只剩小烟的系列 B, 实际 %+v", items)
	}
}

// RPC 的系列清单 (平铺与分组两处) 带上系列的类型, 看第一集: 网关按它给量词 (音声「集」、喊麦「首」)。
func Test系列清单_RPC带系列的类型(t *testing.T) {
	repo := &fakeFilterRepo{eps: []SeriesEpisode{
		{ID: 1, Series: "A", EpisodeNo: 1, VoiceType: "audio_drama"}, {ID: 2, Series: "A", EpisodeNo: 2, VoiceType: "hanmai"},
		{ID: 3, Series: "性感妈妈", EpisodeNo: 1, VoiceType: "hanmai"}, {ID: 4, Series: "性感妈妈", EpisodeNo: 2, VoiceType: "hanmai"},
	}}
	resp, err := NewAPI(&service{repo: repo}).ListSeries(context.Background(), connect.NewRequest(&voicev1.ListSeriesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, it := range resp.Msg.GetItems() {
		got[it.GetSeries()] = it.GetVoiceType()
	}
	for _, g := range resp.Msg.GetGroups() {
		for _, it := range g.GetItems() {
			if it.GetVoiceType() != got[it.GetSeries()] {
				t.Errorf("分组里 %s 的类型 %q 应与平铺清单相同 %q", it.GetSeries(), it.GetVoiceType(), got[it.GetSeries()])
			}
		}
	}
	if got["A"] != "audio_drama" || got["性感妈妈"] != "hanmai" {
		t.Fatalf("系列的类型应看第一集: A audio_drama / 性感妈妈 hanmai, 实际 %v", got)
	}
}

// ===== 维度统计: 作者计数按类型 =====

// RPC 的 voice_type 交给仓储取素材 (类型过滤落在取素材的 SQL 上), 不传 = 空串。
func Test维度统计_类型交给仓储(t *testing.T) {
	repo := &fakeFilterRepo{works: []shared.FacetWork{{ID: 1, Raw: "千媚"}, {ID: 2, Raw: "千媚、小烟"}}}
	api := NewAPI(&service{repo: repo, urlBuilder: shared.NewURLBuilder("https://cdn.example.invalid")})
	resp, err := api.ListFacetStats(context.Background(), connect.NewRequest(&voicev1.ListFacetStatsRequest{
		Dim: facetv1.Dim_DIM_AUTHOR, VoiceType: "hanmai"}))
	if err != nil {
		t.Fatal(err)
	}
	if repo.facetType != "hanmai" || repo.facetDim != shared.DimAuthor {
		t.Fatalf("仓储应收到 dim=作者 type=hanmai, 实际 dim=%v type=%q", repo.facetDim, repo.facetType)
	}
	if items := resp.Msg.GetItems(); len(items) != 2 || items[0].GetValue() != "千媚" || items[0].GetCount() != 2 {
		t.Fatalf("计数应照仓储给的素材拆名统计, 实际 %+v", items)
	}
	if _, err := api.ListFacetStats(context.Background(), connect.NewRequest(&voicev1.ListFacetStatsRequest{
		Dim: facetv1.Dim_DIM_AUTHOR})); err != nil || repo.facetType != "" {
		t.Fatalf("不传类型应是空串, 实际 %q err=%v", repo.facetType, err)
	}
}

// 取素材的 SQL: 给了类型才有类型条件 (带表名), 不给不加。
func Test维度统计_取素材的SQL按类型过滤(t *testing.T) {
	run := func(voiceType string) string {
		db, sqls := mediatest.CaptureSQL(t)
		if _, err := (&repository{db: db}).ListFacetWorks(context.Background(), shared.DimAuthor, voiceType); err != nil {
			t.Fatal(err)
		}
		all := strings.Join(sqls(), "\n")
		if !strings.Contains(all, "voice.author AS raw") {
			t.Fatalf("没有记到取素材的 SQL (阳性对照): %s", all)
		}
		return all
	}
	if sql := run("hanmai"); !strings.Contains(sql, "voice.voice_type = 'hanmai'") {
		t.Fatalf("给了类型应按类型过滤:\n%s", sql)
	}
	if sql := run(""); strings.Contains(sql, "voice_type") {
		t.Fatalf("不给类型不该有类型条件:\n%s", sql)
	}
}
