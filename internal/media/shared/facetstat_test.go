package shared

import (
	"reflect"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/namelist"
)

var actressCol = DimColumn{Column: "actress", Match: MatchContains, Sep: namelist.Comma, Person: true}

// 合演拆分是 av 的领域规则 —— 浏览页"凪ひかる 25"点进去必须恰好 25 部。用例取自实测写法: 逗号后带空格。
// works 按「新的在前」给, 配图取第一个有封面的。
func TestAggregateFacetStatsSplitsCast(t *testing.T) {
	works := []FacetWork{
		{ID: 9, Raw: "鷲尾めい, 凪ひかる", Cover: "c9", Year: 2024},
		{ID: 8, Raw: "凪ひかる", Cover: "", Year: 2023},
		{ID: 7, Raw: " 佐山愛 ,", Cover: "c7", Year: 2020},   // 两侧空白与空段不产生"空名"主演
		{ID: 6, Raw: "佐山愛, 佐山愛", Cover: "c6", Year: 2019}, // 同一串里重复的名字只记一次
		{ID: 5, Raw: "JULIA", Cover: "c5"},
		{ID: 4, Raw: "鷲尾めい", Cover: "c4", Year: 2018},
	}
	want := []FacetStat{
		{Value: "佐山愛", Count: 2, Image: "c7", FirstYear: 2019, LastYear: 2020},
		{Value: "凪ひかる", Count: 2, Image: "c9", FirstYear: 2023, LastYear: 2024},
		{Value: "鷲尾めい", Count: 2, Image: "c9", FirstYear: 2018, LastYear: 2024},
		{Value: "JULIA", Count: 1, Image: "c5"},
	}
	if got := AggregateFacetStats(works, actressCol, false, "", 0, FacetOrderCount); !reflect.DeepEqual(got, want) {
		t.Fatalf("拆分 / 计数 / 排序 / 配图不符\ngot  %+v\nwant %+v", got, want)
	}
	if got := AggregateFacetStats(works, actressCol, false, "", 2, FacetOrderCount); !reflect.DeepEqual(got, want[:2]) {
		t.Fatalf("limit 截断不符\ngot  %+v", got)
	}
	// keyword 不分大小写, 只留包含它的取值
	if got := AggregateFacetStats(works, actressCol, false, "juli", 0, FacetOrderCount); len(got) != 1 || got[0].Value != "JULIA" {
		t.Fatalf("keyword 过滤不符: %+v", got)
	}
}

// 系列: 封面是最新的三卷 (works 的顺序就是新的在前, 跳过没有封面的), 制作取最新一部的, 年份跨度取已知年份。
func TestAggregateFacetStatsSeries(t *testing.T) {
	col := DimColumn{Column: "series", Match: MatchExact}
	works := []FacetWork{
		{ID: 40, Raw: "S", Cover: "v4", Maker: "新社", Year: 2024},
		{ID: 30, Raw: "S", Cover: "", Maker: "旧社", Year: 2022}, // 没有封面的那卷跳过
		{ID: 20, Raw: "S", Cover: "v2", Year: 2021},
		{ID: 10, Raw: "S", Cover: "v1", Year: 2020},
		{ID: 9, Raw: "S", Cover: "v0", Year: 2019}, // 第四张封面不带
		{ID: 11, Raw: "T", Cover: "t1"},
	}
	got := AggregateFacetStats(works, col, true, "", 0, FacetOrderCount)
	want := []FacetStat{
		{Value: "S", Count: 5, Image: "v4", Images: []string{"v4", "v2", "v1"}, Maker: "新社", FirstYear: 2019, LastYear: 2024},
		{Value: "T", Count: 1, Image: "t1", Images: []string{"t1"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("系列聚合不符\ngot  %+v\nwant %+v", got, want)
	}
	// 非系列维度不带卷封面与制作
	if got := AggregateFacetStats(works, col, false, "", 1, FacetOrderCount); got[0].Images != nil || got[0].Maker != "" {
		t.Fatalf("非系列维度不该带 images / maker: %+v", got[0])
	}
}

// 说明: 年份跨度、常在的厂牌 (前 2)、一起出演的人 (去掉自己)。
func TestSummarize(t *testing.T) {
	works := []SummaryWork{
		{ID: 1, Year: 2020, Maker: "S1", Cast: "A, B"},
		{ID: 2, Year: 2023, Maker: "S1", Cast: "A, C, B"},
		{ID: 3, Year: 0, Maker: "MOODYZ", Cast: "A"},
		{ID: 4, Year: 2021, Maker: "IDEA", Cast: "A, C"},
	}
	got := Summarize(works, actressCol, namelist.Comma, "A", true)
	want := FacetSummary{
		Count: 4, FirstYear: 2020, LastYear: 2023,
		TopMakers: []NameCount{{"S1", 2}, {"IDEA", 1}},
		CoStars:   []NameCount{{"B", 2}, {"C", 2}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("说明不符\ngot  %+v\nwant %+v", got, want)
	}
	// 厂牌维度不给「常在的厂牌」; 非人名维度不给「一起出演」
	got = Summarize(works, DimColumn{Column: "maker"}, namelist.Comma, "S1", false)
	if len(got.TopMakers) != 0 || len(got.CoStars) != 0 {
		t.Fatalf("厂牌维度不该带 topMakers / coStars: %+v", got)
	}
}

// 分子库的类型 (voice): 件数按子库拆开, 按子库名升序, 各项之和 = Count; 不分子库 (Kind 恒空) 时不给。
func TestSummarize_按子库拆开(t *testing.T) {
	works := []SummaryWork{{ID: 1, Kind: "hanmai"}, {ID: 2, Kind: "audio_drama"}, {ID: 3, Kind: "hanmai"}, {ID: 4, Kind: "hanmai"}}
	got := Summarize(works, DimColumn{Column: "author", Person: true}, "、", "x", false)
	if want := []NameCount{{"audio_drama", 1}, {"hanmai", 3}}; !reflect.DeepEqual(got.KindCounts, want) || got.Count != 4 {
		t.Fatalf("按子库拆开应 %v (count 4), 实际 %v (count %d)", want, got.KindCounts, got.Count)
	}
	if got := Summarize([]SummaryWork{{ID: 1}, {ID: 2}}, actressCol, namelist.Comma, "A", true); got.KindCounts != nil {
		t.Fatalf("不分子库时不该有 KindCounts: %v", got.KindCounts)
	}
	if p := FacetSummaryToProto(got); len(p.GetKindCounts()) != 2 || p.GetKindCounts()[1].GetName() != "hanmai" || p.GetKindCounts()[1].GetCount() != 3 {
		t.Fatalf("映射不符: %v", p.GetKindCounts())
	}
	// 子库列: 不分子库的类型恒为空串 (⛔ 拼出 COALESCE(, '') 这种坏 SQL), 分子库的取那一列
	if sel := (SummarySource{IDColumn: "av.id", YearExpr: "0", MakerExpr: "''", CastExpr: "''"}).summarySelect(); !strings.HasSuffix(sel, "'' AS kind") {
		t.Fatalf("不分子库时子库列应为空串: %s", sel)
	}
	if sel := (SummarySource{IDColumn: "voice.id", YearExpr: "0", MakerExpr: "''", CastExpr: "voice.author", KindExpr: "voice.voice_type"}).summarySelect(); !strings.HasSuffix(sel, "COALESCE(voice.voice_type, '') AS kind") {
		t.Fatalf("子库列应取 KindExpr: %s", sel)
	}
}

// 各匹配方式生成的 WHERE —— ListBy<维度> 与维度页说明共用这一份。
func TestDimColumnWhere(t *testing.T) {
	// 只生成 SQL、不连库 (同 projection_test 的 dryRunDB, 那个在外部测试包里)。
	db, err := gorm.Open(
		mysql.New(mysql.Config{DSN: "dry:run@tcp(127.0.0.1:3306)/x", SkipInitializeWithVersion: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true},
	)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		col  DimColumn
		want string
		vars []any
	}{
		{DimColumn{Column: "series"}, "series = ?", []any{"S"}},
		{DimColumn{Column: "maker", Match: MatchContains}, "maker LIKE ?", []any{"%S%"}},
		{DimColumn{Column: "actors", Match: MatchCommaSet}, "FIND_IN_SET(?, REGEXP_REPLACE(REGEXP_REPLACE(actors, '^[[:space:]]+|[[:space:]]+$', ''), '[[:space:]]*,[[:space:]]*', ','))", []any{"S"}},
		{DimColumn{Column: "label", Match: MatchExactBinary}, "label = ? AND label COLLATE utf8mb4_bin = ?", []any{"S", "S"}},
		{DimColumn{Column: "voice.author", Match: MatchSepList, Sep: "、"}, "CONCAT(?, voice.author, ?) LIKE ?", []any{"、", "、", "%、S、%"}},
	}
	for _, c := range cases {
		stmt := c.col.Where(db.Table("t"), "S").Find(&[]map[string]any{}).Statement
		sql := stmt.SQL.String()
		if want := "SELECT * FROM `t` WHERE " + c.want; sql != want {
			t.Errorf("SQL 不符\ngot  %s\nwant %s", sql, want)
		}
		if !reflect.DeepEqual(stmt.Vars, c.vars) {
			t.Errorf("%s 参数不符: %v", c.want, stmt.Vars)
		}
	}
	if got := (DimColumn{Column: "voice.author", Sep: "、"}).Values("小烟、小琳"); !reflect.DeepEqual(got, []string{"小烟", "小琳"}) {
		t.Errorf("顿号拆分不符: %v", got)
	}
}
