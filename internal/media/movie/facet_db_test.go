package movie

import (
	"context"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/testdb"
)

// 落库测试: 排名 (ListFacetStats) 上每个取值的部数 = 拿它去 ListByDirector / ListByActor / ListByCountry 查到的总数。
// 测试库由 scripts/ci_test_schema.sh 按 schema.sql 建; 没有 GEASS_TEST_DB_DSN 时本地跳过, CI 必跑。

// movieRow 一行测试数据; 空串落库为 NULL。
type movieRow struct {
	id                       int64
	country, director, actor string
	rating                   float64
	backdrop, cover          string
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// openMovieDB 连测试库并清空 movie。⛔ 库名不含 test 时拒绝 (清表是破坏性的)。
func openMovieDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.Open(t)
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(name, "test") {
		t.Fatalf("库名 %q 不像测试库, 拒绝清表", name)
	}
	if err := db.Exec("DELETE FROM movie").Error; err != nil {
		t.Fatalf("清空 movie 失败 (测试库没按 schema.sql 建表?): %v", err)
	}
	t.Cleanup(func() { db.Exec("DELETE FROM movie") })
	return db
}

func insertMovies(t *testing.T, db *gorm.DB, rows ...movieRow) {
	t.Helper()
	for _, r := range rows {
		err := db.Table("movie").Create(map[string]any{
			"id": r.id, "title_cn": "m" + string(rune('a'+r.id)), "country": nullIfEmpty(r.country),
			"director": nullIfEmpty(r.director), "actors": nullIfEmpty(r.actor), "rating": r.rating,
			"backdrop_url": nullIfEmpty(r.backdrop), "cover_url": nullIfEmpty(r.cover), "media_folder": "/m/",
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", r.id, err)
		}
	}
}

// 线上数据里有的写法都放进来: 逗号后带空格、整格两端带空格、同一格写两次、合拍片多国家。
var facetFixture = []movieRow{
	{id: 1, country: "US,GB", director: "诺兰", actor: "马修,安妮", rating: 8.6, backdrop: "b1.jpg", cover: "c1.jpg"},
	{id: 2, country: "US", director: "诺兰,乔纳森·诺兰", actor: "芦田爱菜, 冈田将生", rating: 9.0, cover: "c2.jpg"},
	{id: 3, country: " CN ", director: "张艺谋", actor: " 冈田将生 ,巩俐", rating: 7.0},
	{id: 4, country: "US,US", director: "维伦纽瓦", actor: "安妮", rating: 9.0, backdrop: "b4.jpg", cover: "c4.jpg"},
	{id: 5},
}

func TestDB_排名部数等于点进去的总数(t *testing.T) {
	db := openMovieDB(t)
	insertMovies(t, db, facetFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	ctx := context.Background()
	listBy := map[shared.FacetDim]func(v string) (*Page, error){
		shared.DimDirector: func(v string) (*Page, error) { return svc.ListByDirector(ctx, v, 1, 50) },
		shared.DimActor:    func(v string) (*Page, error) { return svc.ListByActor(ctx, v, 1, 50) },
		shared.DimCountry:  func(v string) (*Page, error) { return svc.ListByCountry(ctx, v, 1, 50) },
	}
	got := map[string]shared.FacetStat{}
	for dim, list := range listBy {
		stats, err := svc.ListFacetStats(ctx, dim, "", 0, shared.FacetOrderCount)
		if err != nil {
			t.Fatal(err)
		}
		if len(stats) == 0 {
			t.Fatalf("维度 %d 没有统计出任何取值", dim)
		}
		for _, s := range stats {
			got[s.Value] = s
			p, err := list(s.Value)
			if err != nil {
				t.Fatal(err)
			}
			if p.Total != int64(s.Count) {
				t.Errorf("维度 %d 取值 %q: 排名 %d 部, 点进去 %d 部", dim, s.Value, s.Count, p.Total)
			}
		}
	}
	// 阳性对照: 带空格的那几格确实被计数且查得到; 同一格写两次只算一部。
	for v, n := range map[string]int{"US": 3, "GB": 1, "CN": 1, "冈田将生": 2, "安妮": 2, "诺兰": 2} {
		if got[v].Count != n {
			t.Errorf("%q 应是 %d 部, 实际 %d", v, n, got[v].Count)
		}
	}
	// 配图: 评分最高 (同分 id 大的在前) 且有图的那部, 横版剧照优先、没有取封面; 都没有为空串。年份跨度不给。
	for v, img := range map[string]string{
		"US":   "https://cdn.example.invalid/b4.jpg", // 2 与 4 同为 9.0 分, 取 id 大的 4
		"冈田将生": "https://cdn.example.invalid/c2.jpg", // 2 没有横版剧照 → 封面
		"CN":   "",                                   // 3 没有任何图
	} {
		if got[v].Image != img || got[v].FirstYear != 0 {
			t.Errorf("%q 配图应为 %q 且不给年份, 实际 %+v", v, img, got[v])
		}
	}
	// used-* 清单与排名同一个拆法: 清单里的每个人都在排名里。
	actors, err := svc.ListUsedActors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range actors {
		if _, ok := got[a]; !ok {
			t.Errorf("清单里的 %q 不在排名里", a)
		}
	}
	if _, err := svc.ListFacetStats(ctx, shared.DimMaker, "", 0, shared.FacetOrderCount); err == nil {
		t.Fatal("movie 没有厂牌维度, 应报不支持")
	}
}
