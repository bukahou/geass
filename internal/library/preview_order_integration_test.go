package library

import (
	"context"
	"slices"
	"testing"
	"time"
)

// 落库测试: 片单列表里的封面, 就是点进去看到的前几部, 先后也一样。
// 加入时间只到秒, 同一秒加进来的几部要有固定的先后。
// 期望的顺序由测试自己排 (见 pagingFixture.sorted), 不取自被测的查询。
func Test落库_片单封面与点进去的顺序一致(t *testing.T) {
	db := openLibraryTestDB(t)
	early := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	late := early.Add(time.Second)
	item := func(mt string, id int64, at time.Time) CollectionItem {
		return CollectionItem{MediaType: mt, MediaID: id, AddedAt: at}
	}

	for _, c := range []struct {
		name  string
		seeds []CollectionItem
		types []string
	}{
		{"同一类型, 同一秒六部", []CollectionItem{
			item("movie", 992004, early), item("movie", 992001, early), item("movie", 992006, early),
			item("movie", 992003, early), item("movie", 992005, early), item("movie", 992002, early),
		}, nil},
		{"四种类型, 同一秒", []CollectionItem{
			item("movie", 992001, early), item("anime", 992009, early), item("drama", 992005, early),
			item("album", 992007, early), item("anime", 992002, early), item("movie", 992008, early),
		}, nil},
		{"最新一部单独一秒, 后两部要从同一秒的几部里取", []CollectionItem{
			item("anime", 992001, early), item("anime", 992002, early), item("anime", 992003, early),
			item("anime", 992004, early), item("anime", 992009, late),
		}, nil},
		{"只看视频类型", []CollectionItem{
			item("album", 992001, early), item("movie", 992003, early), item("anime", 992006, early),
			item("drama", 992004, early), item("anime", 992005, early), item("movie", 992002, early),
		}, []string{"anime", "drama", "movie"}},
		{"不到三部", []CollectionItem{item("movie", 992002, early), item("anime", 992001, early)}, nil},
		// 对照: 时间都不同, 只靠时间就排得出来
		{"时间都不同", []CollectionItem{
			item("anime", 992001, early), item("anime", 992002, late), item("anime", 992003, late.Add(time.Second)),
			item("anime", 992004, late.Add(2*time.Second)),
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPagingFixture(t, db, c.seeds)
			inScope := c.seeds
			if len(c.types) > 0 {
				inScope = slices.DeleteFunc(slices.Clone(c.seeds), func(it CollectionItem) bool { return !slices.Contains(c.types, it.MediaType) })
			}
			want := p.sorted(inScope)
			want = want[:min(3, len(want))]

			if got := p.preview(c.types); !slices.Equal(got, want) {
				t.Errorf("片单列表的封面\n实际 %v\n应为 %v", got, want)
			}
			d, err := p.svc.GetCollection(context.Background(), p.user, p.id, c.types, ListPage{Page: 1, Size: 3})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(d.Items, want) {
				t.Errorf("点进去的前几部\n实际 %v\n应为 %v", d.Items, want)
			}
		})
	}
}

// preview 片单列表里这张片单的封面。
func (p *pagingFixture) preview(types []string) []MediaRef {
	p.t.Helper()
	list, err := p.svc.ListCollections(context.Background(), p.user, "", types, nil)
	if err != nil {
		p.t.Fatal(err)
	}
	for _, v := range list.Items {
		if v.ID == p.id {
			return v.Preview
		}
	}
	p.t.Fatalf("片单列表里没有刚建的片单 %d", p.id)
	return nil
}
