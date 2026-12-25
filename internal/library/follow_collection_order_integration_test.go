package library

import (
	"cmp"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 落库测试: 内置片单「在追」的封面与点进去的顺序, 就是「在追」列表的顺序 (最近追的在前)。
// 期望的顺序由测试自己排 (追的时间倒序、类型、作品 id), 不取自被测的查询。
func Test落库_内置片单在追与在追列表顺序一致(t *testing.T) {
	db := openLibraryTestDB(t)
	early := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	follow := func(mt string, id int64, at time.Time) Follow { return Follow{MediaType: mt, MediaID: id, Since: at} }

	for _, c := range []struct {
		name  string
		seeds []Follow
		types []string
	}{
		// 主键是 (用户, 类型, 作品 id), 不排序时按它出来; 所以让最近追的排在主键的末尾
		{"id 大的后追", []Follow{
			follow("anime", 993001, early), follow("anime", 993002, early.Add(time.Second)),
			follow("anime", 993003, early.Add(2*time.Second)), follow("anime", 993004, early.Add(3*time.Second)),
		}, nil},
		{"两种类型, 后追的是剧集", []Follow{
			follow("anime", 993001, early), follow("anime", 993002, early),
			follow("drama", 993001, early.Add(time.Hour)), follow("drama", 993002, early.Add(2*time.Hour)),
		}, nil},
		{"只看一类", []Follow{
			follow("anime", 993001, early), follow("anime", 993002, early.Add(time.Second)),
			follow("drama", 993003, early.Add(time.Hour)),
		}, []string{"anime"}},
		{"同一秒追的几部", []Follow{
			follow("drama", 993001, early), follow("anime", 993004, early), follow("anime", 993002, early),
			follow("drama", 993005, early.Add(time.Second)),
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			svc, user := NewLibraryService(NewLibraryRepository(db), nil, nil, nil), newLibraryTestUser(t, db)
			var kept []Follow
			for _, f := range c.seeds {
				if err := db.Exec("INSERT INTO follows (user_id, media_type, media_id, since) VALUES (?, ?, ?, ?)", user, f.MediaType, f.MediaID, f.Since).Error; err != nil {
					t.Fatal(err)
				}
				if len(c.types) == 0 || slices.Contains(c.types, f.MediaType) {
					kept = append(kept, f)
				}
			}
			slices.SortFunc(kept, func(a, b Follow) int {
				return cmp.Or(b.Since.Compare(a.Since), cmp.Compare(a.MediaType, b.MediaType), cmp.Compare(a.MediaID, b.MediaID))
			})
			want := make([]MediaRef, 0, len(kept))
			for _, f := range kept {
				want = append(want, MediaRef{MediaType: f.MediaType, MediaID: f.MediaID})
			}

			cover := followingCollection(t, svc, user, c.types)
			if top := want[:min(3, len(want))]; !slices.Equal(cover.Preview, top) {
				t.Errorf("封面\n实际 %v\n应为 %v", cover.Preview, top)
			}
			d, err := svc.GetCollection(ctx, user, cover.ID, c.types, ListPage{Page: 1, Size: 20})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(d.Items, want) {
				t.Errorf("点进去\n实际 %v\n应为 %v", d.Items, want)
			}
			l, err := svc.ListFollows(ctx, user, c.types, ListPage{Page: 1, Size: 20})
			if err != nil {
				t.Fatal(err)
			}
			if got := followRefs(l.Items); !slices.Equal(got, want) {
				t.Errorf("「在追」列表\n实际 %v\n应为 %v", got, want)
			}
		})
	}
}

// followingCollection 片单列表里的内置片单「在追」。
func followingCollection(t *testing.T, svc Service, user binuuid.ID, types []string) CollectionView {
	t.Helper()
	list, err := svc.ListCollections(context.Background(), user, "", types, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list.Items {
		if v.AutoKey != nil && *v.AutoKey == AutoFollowing {
			return v
		}
	}
	t.Fatal("片单列表里没有内置片单「在追」")
	return CollectionView{}
}
