package library

import (
	"cmp"
	"context"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 落库测试: 手建片单一页一页翻, 翻页途中移出、加入作品, 剩下的一部不漏、一部不重。
// 期望的顺序由测试自己排 (加入时间倒序、类型、作品 id), 不取自被测的查询。
func Test落库_片单按上一部翻页(t *testing.T) {
	db := openLibraryTestDB(t)
	base := time.Date(2026, 3, 1, 23, 59, 50, 0, time.UTC)
	// 48 部: 每 12 部是同一秒加进来的 (四种类型混着), 一页 5 部时每一页都切在同一秒中间
	seeded := make([]CollectionItem, 0, 48)
	for i := range 48 {
		seeded = append(seeded, CollectionItem{
			MediaType: []string{"movie", "anime", "drama", "album"}[i%4], MediaID: int64(990500 + (i*7)%48), AddedAt: base.Add(time.Duration(i/12) * time.Second),
		})
	}

	for _, c := range []struct {
		name  string
		seeds []CollectionItem
		size  int
		// between 每翻完一页做一次 (page 从 1 起, got = 这一页)
		between func(p *pagingFixture, page int, got []MediaRef)
	}{
		{"中途不动", seeded, 5, nil},
		{"中途不动, 一页 40", seeded, 40, nil},
		{"每页移出三部", seeded, 5, func(p *pagingFixture, _ int, got []MediaRef) {
			p.remove(got[:min(3, len(got))])
		}},
		{"每页移出最后一部", seeded, 5, func(p *pagingFixture, _ int, got []MediaRef) {
			p.remove(got[len(got)-1:])
		}},
		{"整页全移出", seeded, 5, func(p *pagingFixture, _ int, got []MediaRef) { p.remove(got) }},
		{"每页加进两部新的", seeded, 5, func(p *pagingFixture, page int, _ []MediaRef) {
			for i := range 2 {
				p.add("movie", int64(991000+page*10+i))
			}
		}},
		{"移出后又加回来 (排到最前, 不再出现)", seeded, 5, func(p *pagingFixture, _ int, got []MediaRef) {
			p.remove(got[:1])
			p.add(got[0].MediaType, got[0].MediaID)
		}},
		{"恰好整页", seeded[:10], 5, nil},
		{"一部", seeded[:1], 5, nil},
		{"空的", nil, 5, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPagingFixture(t, db, c.seeds)
			want := p.sorted(c.seeds)
			var got []MediaRef
			pg := ListPage{Page: 1, Size: c.size}
			for page := 1; ; page++ {
				if page > len(c.seeds)+2 {
					t.Fatalf("翻不完: 已经翻了 %d 页", page)
				}
				d, err := p.svc.GetCollection(context.Background(), p.user, p.id, nil, pg)
				if err != nil {
					t.Fatalf("第 %d 页: %v", page, err)
				}
				if (d.Last == nil) != (len(d.Items) == 0) {
					t.Fatalf("第 %d 页 %d 部, 位置是 %+v: 有作品才有位置", page, len(d.Items), d.Last)
				}
				got = append(got, d.Items...)
				if len(d.Items) < c.size {
					break
				}
				if c.between != nil {
					c.between(p, page, d.Items)
				}
				// 网关把页码与位置一起给; 有位置时不该看页码 (给一个翻过头的, 看了它就取不到东西)
				pg = ListPage{Page: 99, Size: c.size, After: d.Last}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("翻到的与应有的不同\n翻到 %d 部: %v\n应有 %d 部: %v", len(got), got, len(want), want)
			}
		})
	}
}

// 游标可以被改成任何值: 位置不像列表给出来的就是请求错, ⛔ 不能查出内部错误, 也不能当成没给。
func Test落库_片单位置无效(t *testing.T) {
	db := openLibraryTestDB(t)
	p := newPagingFixture(t, db, []CollectionItem{{MediaType: "movie", MediaID: 1, AddedAt: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}})
	at := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	movie := MediaRef{MediaType: "movie", MediaID: 9}
	get := func(after ListPosition) (*CollectionDetail, error) {
		return p.svc.GetCollection(context.Background(), p.user, p.id, nil, ListPage{Page: 1, Size: 5, After: &after})
	}
	for name, after := range map[string]ListPosition{
		"没有时间":      {MediaRef: movie},
		"时间太早":      {SortedAt: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), MediaRef: movie},
		"时间到了库外":    {SortedAt: time.Date(9999, 12, 31, 23, 0, 0, 0, time.UTC), MediaRef: movie},
		"类型不认识":     {SortedAt: at, MediaRef: MediaRef{MediaType: "x' OR 1=1 -- ", MediaID: 9}},
		"没有类型":      {SortedAt: at, MediaRef: MediaRef{MediaID: 9}},
		"作品 id 是负数": {SortedAt: at, MediaRef: MediaRef{MediaType: "movie", MediaID: -1}},
	} {
		if _, err := get(after); err != ErrBadItemPosition {
			t.Errorf("%s: 应报 %v, 实际 %v", name, ErrBadItemPosition, err)
		}
	}
	// 对照: 合法的位置照常取, 不要求那一部真的在片单里
	if d, err := get(ListPosition{SortedAt: at, MediaRef: movie}); err != nil || len(d.Items) != 1 {
		t.Fatalf("合法的位置应取到 1 部, 实际 %+v err=%v", d, err)
	}
	if d, err := get(ListPosition{SortedAt: time.Date(9998, 12, 31, 23, 59, 59, 0, time.UTC), MediaRef: movie}); err != nil || len(d.Items) != 1 {
		t.Fatalf("范围内最晚的时间也要能查, 实际 %+v err=%v", d, err)
	}
}

type pagingFixture struct {
	t    *testing.T
	db   *gorm.DB
	svc  Service
	user binuuid.ID
	id   int64
}

func newPagingFixture(t *testing.T, db *gorm.DB, seeds []CollectionItem) *pagingFixture {
	t.Helper()
	p := &pagingFixture{t: t, db: db, svc: NewLibraryService(NewLibraryRepository(db), nil, nil, nil), user: newLibraryTestUser(t, db)}
	v, err := p.svc.CreateCollection(context.Background(), p.user, "翻页")
	if err != nil {
		t.Fatal(err)
	}
	p.id = v.ID
	for _, it := range seeds {
		if err := db.Exec("INSERT INTO collection_items (collection_id, media_type, media_id, added_at) VALUES (?, ?, ?, ?)", p.id, it.MediaType, it.MediaID, it.AddedAt).Error; err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func (p *pagingFixture) remove(refs []MediaRef) {
	p.t.Helper()
	for _, m := range refs {
		if err := p.svc.RemoveItem(context.Background(), p.user, p.id, m.MediaType, m.MediaID); err != nil {
			p.t.Fatal(err)
		}
	}
}

func (p *pagingFixture) add(mt string, id int64) {
	p.t.Helper()
	if err := p.svc.AddItem(context.Background(), p.user, p.id, mt, id); err != nil {
		p.t.Fatal(err)
	}
}

func (p *pagingFixture) sorted(seeds []CollectionItem) []MediaRef {
	s := slices.Clone(seeds)
	slices.SortFunc(s, func(a, b CollectionItem) int {
		return cmp.Or(b.AddedAt.Compare(a.AddedAt), cmp.Compare(a.MediaType, b.MediaType), cmp.Compare(a.MediaID, b.MediaID))
	})
	out := make([]MediaRef, 0, len(s))
	for _, it := range s {
		out = append(out, MediaRef{MediaType: it.MediaType, MediaID: it.MediaID})
	}
	if n := len(slices.CompactFunc(slices.Clone(out), func(a, b MediaRef) bool { return a == b })); n != len(seeds) {
		p.t.Fatalf("测试数据有重复: %d / %d", n, len(seeds))
	}
	return out
}
