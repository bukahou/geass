package voice

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"connectrpc.com/connect"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/internal/media/mediatest"
)

// ===== 小系列的身份 = (出品方, 系列名) =====

// 同名不同出品方是两个系列; 各自只有一集时谁都不成系列 (按名字认会把两家的一集凑成「两集的系列」)。
// 出品方为空也是身份的一部分: 空只和空归一组。
func Test系列清单_出品方加系列名才是一个系列(t *testing.T) {
	eps := []SeriesEpisode{ // 已按 (出品方, 系列名, 集号, id) 排好
		{ID: 60, Studio: "", Series: "教师妈妈", EpisodeNo: 2, Author: "千媚", DurationSec: 300, VoiceType: "hanmai"},
		{ID: 61, Studio: "", Series: "教师妈妈", EpisodeNo: 3, Author: "千媚", DurationSec: 300, VoiceType: "hanmai"},
		{ID: 70, Studio: "", Series: "只一集", EpisodeNo: 1, Author: "a", DurationSec: 1, VoiceType: "audio_drama"},
		{ID: 71, Studio: "小苮儿", Series: "只一集", EpisodeNo: 1, Author: "b", DurationSec: 1, VoiceType: "audio_drama"},
		{ID: 521, Studio: "步非烟", Season: 2, Series: "教师妈妈", EpisodeNo: 1, Author: "小烟", DurationSec: 1000, VoiceType: "audio_drama"},
		{ID: 522, Studio: "步非烟", Season: 2, Series: "教师妈妈", EpisodeNo: 2, Author: "小烟", DurationSec: 1000, VoiceType: "audio_drama"},
	}
	got := summarizeSeries(eps, SeriesFilter{})
	want := []SeriesSummary{
		{Series: "教师妈妈", Author: "千媚", VoiceType: "hanmai", EpisodeCount: 2, TotalDurationSec: 600, FirstEpisodeID: 60},
		{Series: "教师妈妈", Studio: "步非烟", Season: 2, Author: "小烟", VoiceType: "audio_drama", EpisodeCount: 2, TotalDurationSec: 2000, FirstEpisodeID: 521},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("同名不同出品方应是两个系列, 各自一集的不成系列\ngot  %+v\nwant %+v", got, want)
	}
}

// 系列的季看第一集; 出品方 / 没有出品方 / 季三种筛选。
func Test系列清单_出品方与季筛选(t *testing.T) {
	eps := []SeriesEpisode{
		{ID: 1, Studio: "", Series: "Q", EpisodeNo: 1},
		{ID: 2, Studio: "", Series: "Q", EpisodeNo: 2},
		// 跨季的系列: 第一集在第一季 ⇒ 整个系列算第一季
		{ID: 11, Studio: "步非烟", Season: 1, Series: "跨季", EpisodeNo: 1},
		{ID: 12, Studio: "步非烟", Season: 2, Series: "跨季", EpisodeNo: 2},
		{ID: 21, Studio: "步非烟", Season: 2, Series: "二季", EpisodeNo: 1},
		{ID: 22, Studio: "步非烟", Season: 2, Series: "二季", EpisodeNo: 2},
		{ID: 31, Studio: "小苮儿", Series: "无季", EpisodeNo: 1},
		{ID: 32, Studio: "小苮儿", Series: "无季", EpisodeNo: 2},
	}
	names := func(f SeriesFilter) string {
		var out []string
		for _, x := range summarizeSeries(eps, f) {
			out = append(out, x.Studio+"/"+x.Series)
		}
		return strings.Join(out, ",")
	}
	cases := []struct {
		f    SeriesFilter
		want string
	}{
		{SeriesFilter{}, "/Q,步非烟/二季,小苮儿/无季,步非烟/跨季"}, // 同为两集: 按系列名
		{SeriesFilter{Scope: Scope{Studio: "步非烟"}}, "步非烟/二季,步非烟/跨季"},
		{SeriesFilter{Scope: Scope{Studio: "步非烟", Season: 1}}, "步非烟/跨季"},
		{SeriesFilter{Scope: Scope{Studio: "步非烟", Season: 2}}, "步非烟/二季"},
		{SeriesFilter{Scope: Scope{NoStudio: true}}, "/Q"},
	}
	for _, c := range cases {
		if got := names(c.f); got != c.want {
			t.Errorf("筛选 %+v: got %q want %q", c.f, got, c.want)
		}
	}
	if s := summarizeSeries(eps, SeriesFilter{Scope: Scope{Studio: "步非烟", Season: 1}}); len(s) != 1 || s[0].Season != 1 || s[0].EpisodeCount != 2 {
		t.Fatalf("跨季系列的季应取第一集 (1), 集数仍是全部 (2): %+v", s)
	}
}

// 分组: 出品方按作品数从多到少 (同数按名字), 没有出品方的组最后; 出品方内季从小到大, 没有季的组最后;
// 组内保持平铺清单的顺序。
func Test系列分组_出品方按作品数季从小到大没有出品方最后(t *testing.T) {
	items := []SeriesSummary{ // 平铺清单的顺序 (集数 DESC)
		{Series: "q", Studio: "", EpisodeCount: 12},
		{Series: "a4", Studio: "步非烟", Season: 4, EpisodeCount: 5},
		{Series: "x", Studio: "小苮儿", EpisodeCount: 4},
		{Series: "a2", Studio: "步非烟", Season: 2, EpisodeCount: 3},
		{Series: "a0", Studio: "步非烟", EpisodeCount: 3},
		{Series: "b2", Studio: "步非烟", Season: 2, EpisodeCount: 2},
		{Series: "y", Studio: "千媚", EpisodeCount: 2},
	}
	works := []StudioSeasonCount{
		{Studio: "", Works: 40},
		{Studio: "步非烟", Season: 2, Works: 46}, {Studio: "步非烟", Season: 4, Works: 11}, {Studio: "步非烟", Works: 1},
		{Studio: "小苮儿", Works: 9},
		{Studio: "千媚", Works: 9},
	}
	var got []string
	for _, g := range groupSeries(items, works) {
		var names []string
		for _, x := range g.Items {
			names = append(names, x.Series)
		}
		got = append(got, g.Studio+"#"+strconv.Itoa(int(g.Season))+":"+strings.Join(names, "+"))
	}
	want := "步非烟#2:a2+b2 | 步非烟#4:a4 | 步非烟#0:a0 | 千媚#0:y | 小苮儿#0:x | #0:q"
	if strings.Join(got, " | ") != want {
		t.Fatalf("分组顺序不符\ngot  %s\nwant %s", strings.Join(got, " | "), want)
	}
}

// 出品方清单: 作品数从多到少 (同数按名字), 季从小到大且只列有季号的; 没有出品方的单独计数。
// 系列数用系列清单同一条门槛 (两集以上), 季按第一集。
func Test出品方清单_计数与顺序(t *testing.T) {
	counts := []StudioSeasonCount{
		{Studio: "", Works: 32},
		{Studio: "步非烟", Season: 3, Works: 21}, {Studio: "步非烟", Season: 2, Works: 46}, {Studio: "步非烟", Season: 4, Works: 11},
		{Studio: "小苮儿", Works: 9},
		{Studio: "千媚", Works: 9},
	}
	series := []SeriesSummary{
		{Series: "q1", Studio: ""}, {Series: "q2", Studio: ""},
		{Series: "a", Studio: "步非烟", Season: 2}, {Series: "b", Studio: "步非烟", Season: 2}, {Series: "c", Studio: "步非烟", Season: 4},
		{Series: "x", Studio: "小苮儿"},
	}
	got := buildStudioList(counts, series)
	want := StudioList{
		Items: []StudioStat{
			{Studio: "步非烟", WorkCount: 78, SeriesCount: 3, Seasons: []SeasonStat{
				{Season: 2, WorkCount: 46, SeriesCount: 2}, {Season: 3, WorkCount: 21}, {Season: 4, WorkCount: 11, SeriesCount: 1},
			}},
			{Studio: "千媚", WorkCount: 9},
			{Studio: "小苮儿", WorkCount: 9, SeriesCount: 1},
		},
		NoStudioWorks: 32, NoStudioSeries: 2,
	}
	// 按类型拆开的件数另有测试 (Test出品方清单_按类型拆开); 这里只看总数、系列数与顺序
	clearTypeCounts(&got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("出品方清单不符\ngot  %+v\nwant %+v", got, want)
	}
}

func clearTypeCounts(l *StudioList) {
	l.NoStudioWorkCounts = nil
	for i := range l.Items {
		l.Items[i].WorkCounts = nil
		for j := range l.Items[i].Seasons {
			l.Items[i].Seasons[j].WorkCounts = nil
		}
	}
}

// 同一 (出品方, 季) 跨两个类型时仓储给两行: 合成一季 (⛔ 不出两个同号的季), 各级的件数按类型拆开, 拆开的各项之和 = 总数。
func Test出品方清单_按类型拆开(t *testing.T) {
	counts := []StudioSeasonCount{
		{Studio: "", VoiceType: "audio_drama", Works: 1}, {Studio: "", VoiceType: "hanmai", Works: 2},
		{Studio: "步非烟", Season: 2, VoiceType: "audio_drama", Works: 2}, {Studio: "步非烟", Season: 3, VoiceType: "hanmai", Works: 1},
		{Studio: "步非烟", Season: 2, VoiceType: "hanmai", Works: 1}, {Studio: "步非烟", VoiceType: "audio_drama", Works: 1},
		{Studio: "小苮儿", VoiceType: "hanmai", Works: 2},
	}
	got := buildStudioList(counts, nil)
	want := StudioList{
		Items: []StudioStat{
			{Studio: "步非烟", WorkCount: 5, WorkCounts: TypeCounts{"audio_drama": 3, "hanmai": 2}, Seasons: []SeasonStat{
				{Season: 2, WorkCount: 3, WorkCounts: TypeCounts{"audio_drama": 2, "hanmai": 1}},
				{Season: 3, WorkCount: 1, WorkCounts: TypeCounts{"hanmai": 1}},
			}},
			{Studio: "小苮儿", WorkCount: 2, WorkCounts: TypeCounts{"hanmai": 2}},
		},
		NoStudioWorks: 3, NoStudioWorkCounts: TypeCounts{"audio_drama": 1, "hanmai": 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("按类型拆开不符\ngot  %+v\nwant %+v", got, want)
	}
	// 契约: 段之和 = 总数 (每一级)
	if got.NoStudioWorkCounts.total() != got.NoStudioWorks {
		t.Fatal("没有出品方: 拆开之和应等于总数")
	}
	for _, st := range got.Items {
		if st.WorkCounts.total() != st.WorkCount {
			t.Fatalf("%s: 拆开之和 %d ≠ 总数 %d", st.Studio, st.WorkCounts.total(), st.WorkCount)
		}
		for _, se := range st.Seasons {
			if se.WorkCounts.total() != se.WorkCount {
				t.Fatalf("%s 第 %d 季: 拆开之和 %d ≠ 总数 %d", st.Studio, se.Season, se.WorkCounts.total(), se.WorkCount)
			}
		}
	}
	// 映射: 按类型名升序, 0 不出
	p := studioListToProto(got)
	if s := p.GetItems()[0].GetSeasons()[0].GetWorkCounts(); len(s) != 2 || s[0].GetVoiceType() != "audio_drama" || s[0].GetCount() != 2 || s[1].GetVoiceType() != "hanmai" || s[1].GetCount() != 1 {
		t.Fatalf("季的按类型件数映射不符: %v", s)
	}
	if s := p.GetNoStudioWorkCounts(); len(s) != 2 || s[1].GetCount() != 2 {
		t.Fatalf("没有出品方的按类型件数映射不符: %v", s)
	}
}

// ===== SQL: 分组 / 门槛 / 同一系列都按 (出品方, 系列名) =====

func Test系列聚合与单篇门槛_按出品方加系列名分组(t *testing.T) {
	for name, sql := range map[string]string{"seriesGroupJoin": seriesGroupJoin, "singlesOnlyWhere": singlesOnlyWhere} {
		if !strings.Contains(sql, "GROUP BY COALESCE(studio, ''), series") {
			t.Errorf("%s 必须按 (出品方, 系列名) 分组: %s", name, sql)
		}
	}
	if !strings.Contains(seriesGroupJoin, "g.studio_key = COALESCE(voice.studio, '')") {
		t.Errorf("聚合 JOIN 必须同时对上出品方: %s", seriesGroupJoin)
	}
	if !strings.Contains(singlesOnlyWhere, "(COALESCE(voice.studio, ''), voice.series) IN") {
		t.Errorf("单篇门槛必须按 (出品方, 系列名) 认系列: %s", singlesOnlyWhere)
	}
}

// 给了出品方 (含空串) 才按 (出品方, 系列名) 认; 不给 = 只按名字 (by-facet 的旧行为)。
func Test同一系列_给了出品方才带出品方条件(t *testing.T) {
	studio := ""
	for _, c := range []struct {
		studio *string
		want   string
		absent bool
	}{
		{studio: &studio, want: "COALESCE(voice.studio, '') = ''"},
		{studio: strPtr("步非烟"), want: "COALESCE(voice.studio, '') = '步非烟'"},
		{studio: nil, want: "voice.studio", absent: true},
	} {
		db, sqls := mediatest.CaptureSQL(t)
		if _, _, err := (&repository{db: db}).ListBySeries(context.Background(), "教师妈妈", c.studio, nil, 0, 50); err != nil {
			t.Fatal(err)
		}
		list := mediatest.ListQuery(t, sqls())
		if !strings.Contains(list, "voice.series = '教师妈妈'") {
			t.Fatalf("系列名条件丢了 (阳性对照):\n%s", list)
		}
		if strings.Contains(list, c.want) == c.absent {
			t.Errorf("studio=%v: 期望%s %q:\n%s", c.studio, map[bool]string{true: "没有", false: "含"}[c.absent], c.want, list)
		}
	}
}

// 「其它音声」排除的同系列也按 (出品方, 系列名): 别家的同名系列照样算「其它音声」。
func Test其它音声_排除同系列时带出品方(t *testing.T) {
	db, sqls := mediatest.CaptureSQL(t)
	if _, _, err := (&repository{db: db}).ListByAnyAuthor(context.Background(), []string{"小烟"}, 521, SeriesKey{Studio: "步非烟", Series: "教师妈妈"}, 0, 8); err != nil {
		t.Fatal(err)
	}
	want := "(voice.series IS NULL OR voice.series <> '教师妈妈' OR COALESCE(voice.studio, '') <> '步非烟')"
	if list := mediatest.ListQuery(t, sqls()); !strings.Contains(list, want) {
		t.Fatalf("SQL 缺 %q:\n%s", want, list)
	}
}

// 全部音声的出品方 / 季筛选落到 WHERE; 零值不加任何条件 (老调用方逐条等价)。
func Test全部音声_出品方与季筛选(t *testing.T) {
	run := func(f ListFilter) string {
		db, sqls := mediatest.CaptureSQL(t)
		if _, _, err := (&repository{db: db}).ListOrderBy(context.Background(), OrderByCreatedAt, f, 0, 20); err != nil {
			t.Fatal(err)
		}
		return mediatest.ListQuery(t, sqls())
	}
	if sql := run(ListFilter{}); strings.Contains(sql, "voice.studio =") || strings.Contains(sql, "voice.season") || strings.Contains(sql, "voice.studio IS NULL") {
		t.Fatalf("零值筛选不该有任何出品方 / 季条件:\n%s", sql)
	}
	for _, c := range []struct {
		f    ListFilter
		want string
	}{
		{ListFilter{Scope: Scope{Studio: "步非烟"}}, "voice.studio = '步非烟'"},
		{ListFilter{Scope: Scope{Studio: "步非烟", Season: 2}}, "voice.season = 2"},
		{ListFilter{Scope: Scope{NoStudio: true}}, "(voice.studio IS NULL OR voice.studio = '')"},
	} {
		if sql := run(c.f); !strings.Contains(sql, c.want) {
			t.Errorf("%+v: SQL 缺 %q:\n%s", c.f, c.want, sql)
		}
	}
}

// ===== 守门: 矛盾 / 越界的筛选报 InvalidArgument =====

type fakeScopeRepo struct {
	Repository
	listed bool
}

func (f *fakeScopeRepo) ListOrderBy(context.Context, OrderField, ListFilter, int, int) ([]*Voice, int64, error) {
	f.listed = true
	return nil, 0, nil
}

func (f *fakeScopeRepo) ListSeriesEpisodes(context.Context) ([]SeriesEpisode, error) {
	f.listed = true
	return nil, nil
}

func (f *fakeScopeRepo) ListStudioSeasonCounts(context.Context) ([]StudioSeasonCount, error) {
	return nil, nil
}

func Test筛选_出品方与没有出品方同时给或季为负报参数错(t *testing.T) {
	for _, sc := range []Scope{{Studio: "步非烟", NoStudio: true}, {Season: -1}} {
		repo := &fakeScopeRepo{}
		api := NewAPI(&service{repo: repo})
		_, err := api.ListByOrder(context.Background(), connect.NewRequest(&voicev1.ListByOrderRequest{
			Studio: sc.Studio, NoStudio: sc.NoStudio, Season: sc.Season}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument || repo.listed {
			t.Errorf("ListByOrder %+v: 应 InvalidArgument 且不查库, 实际 %v listed=%v", sc, err, repo.listed)
		}
		_, err = api.ListSeries(context.Background(), connect.NewRequest(&voicev1.ListSeriesRequest{
			Studio: sc.Studio, NoStudio: sc.NoStudio, Season: sc.Season}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument || repo.listed {
			t.Errorf("ListSeries %+v: 应 InvalidArgument 且不查库, 实际 %v listed=%v", sc, err, repo.listed)
		}
	}
	// 阳性对照: 合法筛选照常查库
	repo := &fakeScopeRepo{}
	if _, err := NewAPI(&service{repo: repo}).ListByOrder(context.Background(), connect.NewRequest(&voicev1.ListByOrderRequest{Studio: "步非烟", Season: 2})); err != nil || !repo.listed {
		t.Fatalf("合法筛选应照常查库, 实际 %v listed=%v", err, repo.listed)
	}
	for _, sc := range []Scope{{Studio: "x", NoStudio: true}, {Season: -1}} {
		err := sc.Validate()
		if !errors.Is(err, ErrInvalidScope) {
			t.Fatalf("Validate(%+v) 应返回 ErrInvalidScope, 实际 %v", sc, err)
		}
		// 文案原样进 400 响应体: 必须是一行
		if strings.Contains(err.Error(), "\n") {
			t.Errorf("Validate(%+v) 的文案含换行: %q", sc, err.Error())
		}
	}
}

func strPtr(s string) *string { return &s }
