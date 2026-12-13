package mediatest

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/testdb"
)

// ===== 组合筛选 (ListByFilter / CountFilterOptions) 的落库核对 =====
//
// 各类型的测试把 FilterFixture 写进自己的表, 再交给 CheckFilter 核对:
// 每个筛选项的部数 = 用同一条件调 ListByFilter 的总数, 维度值与 ListBy<维度> 命中同一批, 各种排序翻页不跳不重。

// FilterWork 一部测试作品。
type FilterWork struct {
	ID int64
	// Year 发行年; 0 = release_date 为空。同一年的作品发行日相同 (MM-DD 固定), 用来验同值时按 id 排。
	Year int
	// Added 入库先后 (created_at = 2026-01-01 00:00 + Added 小时); 有重复, 用来验同值时按 id 排。
	Added int
	// Rating 评分; 0 = 为空 (只有有评分列的表写)。
	Rating float64
	Tags   []int64
	// Dims 维度列的原始值 (空串 = NULL), 由各类型的测试按自己的列名写入。
	Dims map[shared.FacetDim]string
	// Completed 是否完结 (只有有 is_completed 列的表写)。
	Completed bool
}

// ReleaseDate 落库用的发行日; Year 为 0 时返回 nil (NULL)。
func (w FilterWork) ReleaseDate() any {
	if w.Year == 0 {
		return nil
	}
	return fmt.Sprintf("%04d-03-01", w.Year)
}

// CreatedAt 落库用的入库时刻。
func (w FilterWork) CreatedAt() string {
	return fmt.Sprintf("2026-01-%02d %02d:00:00", 1+w.Added/24, w.Added%24)
}

// RatingValue 落库用的评分; 0 时返回 nil (NULL)。
func (w FilterWork) RatingValue() any {
	if w.Rating == 0 {
		return nil
	}
	return w.Rating
}

// FilterFixture 12 部作品: 有题材 / 没题材、有年份 / 没年份、同年 / 同入库时刻 / 同评分都有。
// dims[dim][i] 是第 i 部在这个维度上的原始值 (长度必须是 12; 空串 = NULL)。
func FilterFixture(dims map[shared.FacetDim][]string) []FilterWork {
	years := []int{2024, 2024, 2023, 2019, 0, 2015, 2015, 0, 1998, 2024, 2026, 2020}
	added := []int{5, 3, 9, 1, 7, 2, 9, 4, 6, 10, 8, 3}
	ratings := []float64{8.5, 9, 7, 8.5, 0, 6, 9, 0, 7.5, 8, 0, 6}
	tags := [][]int64{{1, 2}, {1}, nil, {2, 3}, {1}, nil, {3}, nil, {1, 2, 3}, {2}, {1}, nil}
	completed := []bool{true, false, true, true, false, true, false, true, true, false, true, true}
	out := make([]FilterWork, 0, len(years))
	for i := range years {
		w := FilterWork{ID: int64(i + 1), Year: years[i], Added: added[i], Rating: ratings[i], Tags: tags[i], Completed: completed[i], Dims: map[shared.FacetDim]string{}}
		for d, vals := range dims {
			if len(vals) != len(years) {
				panic(fmt.Sprintf("维度 %d 的取值应有 %d 个, 实际 %d", d, len(years), len(vals)))
			}
			w.Dims[d] = vals[i]
		}
		out = append(out, w)
	}
	return out
}

// FilterCase 一类的待核对能力。
type FilterCase struct {
	Works []FilterWork
	// List 组合筛选的一页: 作品 id (按返回顺序) 与总数。
	List func(ctx context.Context, f shared.Filter, offset, limit int) ([]int64, int64, error)
	// Counts 各选项的部数。
	Counts func(ctx context.Context) (shared.FilterCounts, error)
	// Sorts 这一类能用的排序。
	Sorts []shared.FilterSort
	// ByFacet 维度值 → 单项接口 (ListBy<维度>) 命中的全部作品 id; Probes 是每个维度要核对的取值。
	ByFacet map[shared.FacetDim]func(ctx context.Context, value string) ([]int64, error)
	Probes  map[shared.FacetDim][]string
	// Completion 这一类有完结状态 (表有 is_completed 列, 装置写了 FilterWork.Completed)。
	Completion bool
}

// CheckFilter 逐项核对 (见文件头)。
func CheckFilter(t *testing.T, c FilterCase) {
	t.Helper()
	ctx := context.Background()
	total := func(f shared.Filter) int {
		t.Helper()
		if f.Sort == 0 {
			f.Sort = shared.SortAdded
		}
		_, n, err := c.List(ctx, f, 0, 100)
		if err != nil {
			t.Fatalf("ListByFilter(%+v) 失败: %v", f, err)
		}
		return int(n)
	}
	counts, err := c.Counts(ctx)
	if err != nil {
		t.Fatalf("CountFilterOptions 失败: %v", err)
	}

	// 题材: 部数 = 只用这个题材筛的总数; 且与装置里数出来的一致 (阳性对照: 装置里每个题材都有作品)
	wantTags := map[int64]int{}
	untagged := 0
	for _, w := range c.Works {
		if len(w.Tags) == 0 {
			untagged++
		}
		for _, id := range w.Tags {
			wantTags[id]++
		}
	}
	if len(counts.Tags) != len(wantTags) {
		t.Errorf("题材个数: 应 %d, 实际 %d (%+v)", len(wantTags), len(counts.Tags), counts.Tags)
	}
	for _, tc := range counts.Tags {
		if tc.Count != wantTags[tc.TagID] {
			t.Errorf("题材 %d: 部数应 %d, 实际 %d", tc.TagID, wantTags[tc.TagID], tc.Count)
		}
		if n := total(shared.Filter{TagIDs: []int64{tc.TagID}}); n != tc.Count {
			t.Errorf("题材 %d: 部数 %d, 但按它筛出 %d", tc.TagID, tc.Count, n)
		}
	}
	if untagged == 0 || counts.Untagged != untagged {
		t.Errorf("没有题材: 应 %d (装置里须 > 0), 实际 %d", untagged, counts.Untagged)
	}
	if n := total(shared.Filter{NoTags: true}); n != counts.Untagged {
		t.Errorf("没有题材: 部数 %d, 但按 noTags 筛出 %d", counts.Untagged, n)
	}
	// 重复的题材 id 只算一次 (同时含 1 和 2)
	if a, b := total(shared.Filter{TagIDs: []int64{1, 2}}), total(shared.Filter{TagIDs: []int64{1, 2, 1}}); a != b || a == 0 {
		t.Errorf("题材 [1 2] 筛出 %d, [1 2 1] 筛出 %d: 应相同且 > 0", a, b)
	}

	// 年份: 每年的部数 = 只筛这一年的总数; 多个年份 (年代展开后的样子) = 各年之和
	wantYears := map[int]int{}
	unknown := 0
	for _, w := range c.Works {
		if w.Year == 0 {
			unknown++
		} else {
			wantYears[w.Year]++
		}
	}
	if len(counts.Years) != len(wantYears) {
		t.Errorf("年份个数: 应 %d, 实际 %d (%+v)", len(wantYears), len(counts.Years), counts.Years)
	}
	byDecade := map[int]int{}
	for _, yc := range counts.Years {
		if yc.Count != wantYears[yc.Year] {
			t.Errorf("年份 %d: 部数应 %d, 实际 %d", yc.Year, wantYears[yc.Year], yc.Count)
		}
		if n := total(shared.Filter{Years: []int{yc.Year}}); n != yc.Count {
			t.Errorf("年份 %d: 部数 %d, 但按它筛出 %d", yc.Year, yc.Count, n)
		}
		byDecade[yc.Year-yc.Year%10] += yc.Count
	}
	for d, want := range byDecade {
		years := make([]int, 0, 10)
		for y := d; y < d+10; y++ {
			years = append(years, y)
		}
		if n := total(shared.Filter{Years: years}); n != want {
			t.Errorf("年代 %d: 各年之和 %d, 但按十个年份筛出 %d", d, want, n)
		}
	}
	if unknown == 0 || counts.UnknownYear != unknown {
		t.Errorf("年份未知: 应 %d (装置里须 > 0), 实际 %d", unknown, counts.UnknownYear)
	}
	if n := total(shared.Filter{YearUnknown: true}); n != counts.UnknownYear {
		t.Errorf("年份未知: 部数 %d, 但按 yearUnknown 筛出 %d", counts.UnknownYear, n)
	}

	// 维度值: 与 ListBy<维度> 命中同一批; 再叠题材 + 年份 = 三个集合的交集
	inTag1y2024 := map[int64]bool{}
	for _, w := range c.Works {
		if w.Year == 2024 && slices.Contains(w.Tags, 1) {
			inTag1y2024[w.ID] = true
		}
	}
	for dim, probes := range c.Probes {
		for _, v := range probes {
			want, err := c.ByFacet[dim](ctx, v)
			if err != nil {
				t.Fatalf("ListBy 维度 %d 值 %q 失败: %v", dim, v, err)
			}
			if len(want) == 0 {
				t.Errorf("维度 %d 值 %q: 单项接口一部都没命中, 探针没有意义", dim, v)
			}
			got := allIDs(t, c, shared.Filter{Sort: shared.SortAdded, Facets: []shared.FacetCond{{Dim: dim, Value: v}}})
			if !sameSet(got, want) {
				t.Errorf("维度 %d 值 %q: 组合筛选命中 %v, 单项接口命中 %v", dim, v, got, want)
			}
			var both []int64
			for _, id := range want {
				if inTag1y2024[id] {
					both = append(both, id)
				}
			}
			got = allIDs(t, c, shared.Filter{Sort: shared.SortAdded, Facets: []shared.FacetCond{{Dim: dim, Value: v}}, TagIDs: []int64{1}, Years: []int{2024}})
			if !sameSet(got, both) {
				t.Errorf("维度 %d 值 %q + 题材 1 + 2024: 应 %v, 实际 %v", dim, v, both, got)
			}
		}
	}

	checkFacetPairs(t, c)
	checkCompletion(t, c, counts, total)

	// 排序与翻页: 每页 5 条翻到底, 顺序 = 装置算出的全序, 张数 = 去重数 = 总数
	for _, s := range c.Sorts {
		got := allIDs(t, c, shared.Filter{Sort: s})
		want := expectedOrder(c.Works, s)
		if !slices.Equal(got, want) {
			t.Errorf("排序 %d: 应 %v, 实际 %v", s, want, got)
		}
	}
}

// checkFacetPairs 两个不同维度同时筛 = 两边单项接口命中的交集 (同一部同时满足); 条件的先后不影响结果。
// 阳性对照: 有两个以上维度的类型, 装置里至少要有一对取值的交集非空、且比两边都小 ——
// 否则「只取其中一个条件」或「两个都不管」的实现也会通过。
func checkFacetPairs(t *testing.T, c FilterCase) {
	t.Helper()
	ctx := context.Background()
	dims := make([]shared.FacetDim, 0, len(c.Probes))
	for d := range c.Probes {
		dims = append(dims, d)
	}
	if len(dims) < 2 {
		return
	}
	slices.Sort(dims)
	hit := func(d shared.FacetDim, v string) []int64 {
		ids, err := c.ByFacet[d](ctx, v)
		if err != nil {
			t.Fatalf("ListBy 维度 %d 值 %q 失败: %v", d, v, err)
		}
		return ids
	}
	discriminating := false
	for i, d1 := range dims {
		for _, d2 := range dims[i+1:] {
			for _, v1 := range c.Probes[d1] {
				for _, v2 := range c.Probes[d2] {
					a, b := hit(d1, v1), hit(d2, v2)
					var want []int64
					for _, id := range a {
						if slices.Contains(b, id) {
							want = append(want, id)
						}
					}
					if len(want) > 0 && len(want) < len(a) && len(want) < len(b) {
						discriminating = true
					}
					got := allIDs(t, c, shared.Filter{Sort: shared.SortAdded, Facets: []shared.FacetCond{{Dim: d1, Value: v1}, {Dim: d2, Value: v2}}})
					if !sameSet(got, want) {
						t.Errorf("维度 %d=%q 且 %d=%q: 应是两边的交集 %v, 实际 %v", d1, v1, d2, v2, want, got)
					}
					swapped := allIDs(t, c, shared.Filter{Sort: shared.SortAdded, Facets: []shared.FacetCond{{Dim: d2, Value: v2}, {Dim: d1, Value: v1}}})
					if !slices.Equal(got, swapped) {
						t.Errorf("维度 %d=%q 且 %d=%q: 换了条件的先后结果不同 %v / %v", d1, v1, d2, v2, got, swapped)
					}
				}
			}
		}
	}
	if !discriminating {
		t.Error("装置里没有一对维度值的交集非空且比两边都小: 多维度同时筛验不到 (补装置)")
	}
}

// checkCompletion 完结 / 连载: 部数 = 只按它筛的总数 = 装置数出来的 (两边都 > 0), 两者之和 = 全部;
// 叠题材 = 交集; 翻页不跳不重。没有完结状态的类型不给这两个数。
func checkCompletion(t *testing.T, c FilterCase, counts shared.FilterCounts, total func(shared.Filter) int) {
	t.Helper()
	if !c.Completion {
		if counts.Completion != nil {
			t.Errorf("这一类没有完结状态, 不该给完结 / 连载部数: %+v", counts.Completion)
		}
		return
	}
	if counts.Completion == nil {
		t.Fatal("这一类有完结状态, 应给完结 / 连载部数")
	}
	yes, no := true, false
	want := map[bool]int{}
	wantTag1 := map[bool][]int64{}
	for _, w := range c.Works {
		want[w.Completed]++
		if slices.Contains(w.Tags, 1) {
			wantTag1[w.Completed] = append(wantTag1[w.Completed], w.ID)
		}
	}
	for _, x := range []struct {
		v    *bool
		name string
		n    int
	}{{&yes, "已完结", counts.Completion.Completed}, {&no, "连载中", counts.Completion.Ongoing}} {
		if want[*x.v] == 0 || x.n != want[*x.v] {
			t.Errorf("%s: 应 %d (装置里须 > 0), 实际 %d", x.name, want[*x.v], x.n)
		}
		if n := total(shared.Filter{Completed: x.v}); n != x.n {
			t.Errorf("%s: 部数 %d, 但按它筛出 %d", x.name, x.n, n)
		}
		got := allIDs(t, c, shared.Filter{Sort: shared.SortAdded, Completed: x.v, TagIDs: []int64{1}})
		if !sameSet(got, wantTag1[*x.v]) {
			t.Errorf("%s + 题材 1: 应 %v, 实际 %v", x.name, wantTag1[*x.v], got)
		}
	}
	if counts.Completion.Completed+counts.Completion.Ongoing != len(c.Works) {
		t.Errorf("已完结 %d + 连载中 %d 应等于全部 %d", counts.Completion.Completed, counts.Completion.Ongoing, len(c.Works))
	}
}

// allIDs 每页 5 条翻到底, 核对张数 = 去重数 = 总数, 返回按顺序的全部 id。
func allIDs(t *testing.T, c FilterCase, f shared.Filter) []int64 {
	t.Helper()
	var out []int64
	var total int64 = -1
	for off := 0; off < 1000; off += 5 {
		ids, n, err := c.List(context.Background(), f, off, 5)
		if err != nil {
			t.Fatalf("ListByFilter(%+v) 失败: %v", f, err)
		}
		if total >= 0 && n != total {
			t.Fatalf("翻页中总数变了: %d → %d", total, n)
		}
		total = n
		out = append(out, ids...)
		if len(ids) < 5 {
			break
		}
	}
	seen := map[int64]bool{}
	for _, id := range out {
		seen[id] = true
	}
	if int64(len(out)) != total || len(seen) != len(out) {
		t.Errorf("筛选 %+v: 张数 %d / 去重 %d / 总数 %d 应相等", f, len(out), len(seen), total)
	}
	return out
}

// expectedOrder 装置按排序算出的全序 (空值排最后, 同值 id 倒序)。
func expectedOrder(works []FilterWork, s shared.FilterSort) []int64 {
	ws := slices.Clone(works)
	key := func(w FilterWork) float64 {
		switch s {
		case shared.SortReleased:
			return float64(w.Year)
		case shared.SortRating:
			return w.Rating
		default:
			return float64(w.Added)
		}
	}
	sort.SliceStable(ws, func(i, j int) bool {
		a, b := key(ws[i]), key(ws[j])
		if a != b {
			return a > b // 空值 (0) 自然排在最后
		}
		return ws[i].ID > ws[j].ID
	})
	out := make([]int64, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.ID)
	}
	return out
}

func sameSet(a, b []int64) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// OpenCleanTables 连测试库并清空这些表 (测试结束再清一次)。⛔ 库名不含 test 时拒绝 (清表是破坏性的)。
// ⛔ tables 只能是常量 (会拼进 SQL)。
func OpenCleanTables(t *testing.T, tables ...string) *gorm.DB {
	t.Helper()
	db := testdb.Open(t)
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(name, "test") {
		t.Fatalf("库名 %q 不像测试库, 拒绝清表", name)
	}
	clean := func() error {
		for _, table := range tables {
			if err := db.Exec("DELETE FROM " + table).Error; err != nil {
				return fmt.Errorf("清空 %s 失败 (测试库没按 schema.sql 建表?): %w", table, err)
			}
		}
		return nil
	}
	if err := clean(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clean() })
	return db
}

// InsertWorkTags 把装置的题材写进关联表。⛔ joinTable / fk 只能是常量。
func InsertWorkTags(t *testing.T, db *gorm.DB, joinTable, fk string, works []FilterWork) {
	t.Helper()
	for _, w := range works {
		for _, tag := range w.Tags {
			if err := db.Exec("INSERT INTO "+joinTable+" ("+fk+", tag_id) VALUES (?, ?)", w.ID, tag).Error; err != nil {
				t.Fatalf("写题材 %d/%d 失败: %v", w.ID, tag, err)
			}
		}
	}
}

// NullIfEmpty 空串落库为 NULL。
func NullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
