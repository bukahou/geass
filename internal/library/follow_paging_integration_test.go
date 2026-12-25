package library

import (
	"cmp"
	"context"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 落库测试: 在追一页一页翻, 翻页途中不追了、新追了, 剩下的一部不漏、一部不重。
// 期望的顺序由测试自己排 (追的时间倒序、类型、作品 id), 不取自被测的查询。
func Test落库_在追按上一部翻页(t *testing.T) {
	db := openLibraryTestDB(t)
	base := time.Date(2026, 3, 1, 23, 59, 50, 0, time.UTC)
	// 60 部: 每 12 部是同一秒追的 (两种类型混着), 一页 5 部时每一页都切在同一秒中间
	seeded := make([]Follow, 0, 60)
	for i := range 60 {
		seeded = append(seeded, Follow{MediaType: []string{"drama", "anime"}[i%2], MediaID: int64(990500 + (i*7)%60), Since: base.Add(time.Duration(i/12) * time.Second)})
	}
	ctx := context.Background()

	for _, c := range []struct {
		name  string
		seeds []Follow
		types []string
		size  int
		// between 每翻完一整页做一次 (page 从 1 起, got = 这一页)
		between func(svc Service, user binuuid.ID, page int, got []MediaRef) error
	}{
		{"中途不动", seeded, nil, 5, nil},
		{"中途不动, 一页 20", seeded, nil, 20, nil},
		{"只看一类, 每页不追两部", seeded, []string{"anime"}, 5, func(svc Service, user binuuid.ID, _ int, got []MediaRef) error {
			return cmp.Or(svc.Unfollow(ctx, user, got[1].MediaType, got[1].MediaID), svc.Unfollow(ctx, user, got[3].MediaType, got[3].MediaID))
		}},
		{"每页不追最后一部", seeded, nil, 5, func(svc Service, user binuuid.ID, _ int, got []MediaRef) error {
			return svc.Unfollow(ctx, user, got[4].MediaType, got[4].MediaID)
		}},
		{"整页全不追", seeded, nil, 5, func(svc Service, user binuuid.ID, _ int, got []MediaRef) error {
			for _, m := range got {
				if err := svc.Unfollow(ctx, user, m.MediaType, m.MediaID); err != nil {
					return err
				}
			}
			return nil
		}},
		{"每页新追两部", seeded, nil, 5, func(svc Service, user binuuid.ID, page int, _ []MediaRef) error {
			return cmp.Or(svc.Follow(ctx, user, "anime", int64(991000+page)), svc.Follow(ctx, user, "drama", int64(991000+page)))
		}},
		{"不追了又追回来 (排到最前, 不再出现)", seeded, nil, 5, func(svc Service, user binuuid.ID, _ int, got []MediaRef) error {
			return cmp.Or(svc.Unfollow(ctx, user, got[4].MediaType, got[4].MediaID), svc.Follow(ctx, user, got[4].MediaType, got[4].MediaID))
		}},
		{"恰好整页", seeded[:10], nil, 5, nil},
		{"一部", seeded[:1], nil, 5, nil},
		{"空的", nil, nil, 5, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, user := NewLibraryService(NewLibraryRepository(db), nil, nil, nil), newLibraryTestUser(t, db)
			var want []Follow
			for _, f := range c.seeds {
				if err := db.Exec("INSERT INTO follows (user_id, media_type, media_id, since) VALUES (?, ?, ?, ?)", user, f.MediaType, f.MediaID, f.Since).Error; err != nil {
					t.Fatal(err)
				}
				if len(c.types) == 0 || slices.Contains(c.types, f.MediaType) {
					want = append(want, f)
				}
			}
			slices.SortFunc(want, func(a, b Follow) int {
				return cmp.Or(b.Since.Compare(a.Since), cmp.Compare(a.MediaType, b.MediaType), cmp.Compare(a.MediaID, b.MediaID))
			})
			first := true
			got := testdb.WalkPages(t, c.size, len(c.seeds)+2, func(after *ListPosition) ([]MediaRef, *ListPosition, error) {
				// 网关把页码与位置一起给; 有位置时不该看页码 (给一个翻过头的, 看了它就取不到东西)
				pg := ListPage{Page: 1, Size: c.size, After: after}
				if after != nil {
					pg.Page = 99
				}
				l, err := svc.ListFollows(ctx, user, c.types, pg)
				if err != nil {
					return nil, nil, err
				}
				if first && l.Total != int64(len(want)) {
					t.Fatalf("总数应是 %d, 实际 %d", len(want), l.Total)
				}
				first = false
				return followRefs(l.Items), l.Last, nil
			}, func(page int, got []MediaRef) {
				if c.between != nil {
					if err := c.between(svc, user, page, got); err != nil {
						t.Fatal(err)
					}
				}
			})
			wantRefs := make([]MediaRef, 0, len(want))
			for _, f := range want {
				wantRefs = append(wantRefs, MediaRef{MediaType: f.MediaType, MediaID: f.MediaID})
			}
			if !slices.Equal(got, wantRefs) {
				t.Fatalf("翻到的与应有的不同\n翻到 %d 部: %v\n应有 %d 部: %v", len(got), got, len(wantRefs), wantRefs)
			}
		})
	}

	// 游标可以被改成任何值: 位置不像列表给出来的就是请求错; 对照: 合法的照常取
	svc, user := NewLibraryService(NewLibraryRepository(db), nil, nil, nil), newLibraryTestUser(t, db)
	anime := MediaRef{MediaType: "anime", MediaID: 9}
	for name, after := range map[string]ListPosition{
		"没有时间":      {MediaRef: anime},
		"时间到了库外":    {SortedAt: time.Date(9999, 12, 31, 23, 0, 0, 0, time.UTC), MediaRef: anime},
		"类型不认识":     {SortedAt: base, MediaRef: MediaRef{MediaType: "x' OR 1=1 -- ", MediaID: 9}},
		"作品 id 是负数": {SortedAt: base, MediaRef: MediaRef{MediaType: "anime", MediaID: -1}},
	} {
		if _, err := svc.ListFollows(ctx, user, nil, ListPage{Page: 1, Size: 5, After: &after}); err != ErrBadFollowPosition {
			t.Errorf("%s: 应报 %v, 实际 %v", name, ErrBadFollowPosition, err)
		}
	}
	if _, err := svc.ListFollows(ctx, user, nil, ListPage{Page: 1, Size: 5, After: &ListPosition{SortedAt: base, MediaRef: anime}}); err != nil {
		t.Fatalf("对照: 合法的位置应照常取, 实际 %v", err)
	}
}

// 接口层 (经网络): 一页的 last 原样放进下一次的 after 就接得上; 离谱的位置报参数错误, ⛔ 不是内部错误。
func Test落库_在追接口按位置翻页(t *testing.T) {
	db := openLibraryTestDB(t)
	user, api := newLibraryTestUser(t, db), libraryClient(t, NewLibraryRepository(db))
	since := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, id := range []int64{990501, 990502} {
		if err := db.Exec("INSERT INTO follows (user_id, media_type, media_id, since) VALUES (?, 'anime', ?, ?)", user, id, since).Error; err != nil {
			t.Fatal(err)
		}
	}
	first, err := api.ListFollows(context.Background(), as(user, &libraryv1.ListFollowsRequest{Page: 1, PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if last := first.Msg.GetLast(); last.GetMedia().GetMediaId() != 990501 || !last.GetSince().AsTime().Equal(since) {
		t.Fatalf("last 应是这一页最后一部的位置, 实际 %v", last)
	}
	second, err := api.ListFollows(context.Background(), as(user, &libraryv1.ListFollowsRequest{Page: 1, PageSize: 1, After: first.Msg.GetLast()}))
	if err != nil || len(second.Msg.GetItems()) != 1 || second.Msg.GetItems()[0].GetMedia().GetMediaId() != 990502 {
		t.Fatalf("第二页应是 990502, 实际 %v err=%v", second, err)
	}
	bad := &libraryv1.FollowPosition{Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: 9}}
	if _, err := api.ListFollows(context.Background(), as(user, &libraryv1.ListFollowsRequest{PageSize: 1, After: bad})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("位置缺时间应报 invalid_argument, 实际 %v", err)
	}
}

func followRefs(rows []*Follow) []MediaRef {
	out := make([]MediaRef, 0, len(rows))
	for _, f := range rows {
		out = append(out, MediaRef{MediaType: f.MediaType, MediaID: f.MediaID})
	}
	return out
}
