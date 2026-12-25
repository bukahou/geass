package favorite

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	"gorm.io/gorm"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

// 落库测试: 收藏一页一页翻, 翻页途中取消、新加, 剩下的一部不漏、一部不重。
// 期望的顺序由测试自己排 (收藏时间倒序、后写入的在前), 不取自被测的查询。
func Test落库_收藏按上一条翻页(t *testing.T) {
	db := testdb.Open(t)
	base := time.Date(2026, 3, 1, 23, 59, 50, 0, time.UTC)
	// 60 部: 每 12 部是同一秒收藏的 (公开私密四种类型混着), 一页 5 部时每一页都切在同一秒中间
	types := []string{mediatype.Movie, mediatype.AV, mediatype.Anime, mediatype.Voice}
	seeded := make([]Favorite, 0, 60)
	for i := range 60 {
		seeded = append(seeded, Favorite{MediaType: types[i%4], MediaID: int64(990500 + (i*7)%60), CreatedAt: base.Add(time.Duration(i/12) * time.Second)})
	}

	for _, c := range []struct {
		name  string
		seeds []Favorite
		types []string
		size  int
		// between 每翻完一整页做一次 (page 从 1 起, got = 这一页)
		between func(p *favoritePaging, page int, got []favoriteRef)
	}{
		{"中途不动", seeded, nil, 5, nil},
		{"中途不动, 一页 20", seeded, nil, 20, nil},
		{"只看公开的两类", seeded, []string{mediatype.Movie, mediatype.Anime}, 5, func(p *favoritePaging, _ int, got []favoriteRef) { p.remove(got[1:3]) }},
		{"只看私密的两类", seeded, []string{mediatype.AV, mediatype.Voice}, 5, func(p *favoritePaging, _ int, got []favoriteRef) { p.remove(got[1:3]) }},
		{"只看一类", seeded, []string{mediatype.Voice}, 4, func(p *favoritePaging, _ int, got []favoriteRef) { p.remove(got[:1]) }},
		{"每页取消三部", seeded, nil, 5, func(p *favoritePaging, _ int, got []favoriteRef) { p.remove(got[:3]) }},
		{"每页取消最后一部", seeded, nil, 5, func(p *favoritePaging, _ int, got []favoriteRef) { p.remove(got[4:]) }},
		{"整页全取消", seeded, nil, 5, func(p *favoritePaging, _ int, got []favoriteRef) { p.remove(got) }},
		{"每页新加两部", seeded, nil, 5, func(p *favoritePaging, page int, _ []favoriteRef) {
			p.add(favoriteRef{mediatype.Movie, int64(991000 + page*10)})
			p.add(favoriteRef{mediatype.AV, int64(991001 + page*10)})
		}},
		{"取消后又收藏回来 (排到最前, 不再出现)", seeded, nil, 5, func(p *favoritePaging, _ int, got []favoriteRef) {
			p.remove(got[4:])
			p.add(got[4])
		}},
		{"恰好整页", seeded[:10], nil, 5, nil},
		{"一部", seeded[:1], nil, 5, nil},
		{"空的", nil, nil, 5, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newFavoritePaging(t, db, c.seeds)
			got := testdb.WalkPages(t, c.size, len(c.seeds)+2, func(after *listposition.Row) ([]favoriteRef, *listposition.Row, error) {
				// 网关把页码与位置一起给; 有位置时不该看页码
				page, err := p.svc.List(context.Background(), p.user, c.types, PageRequest{Page: pageNo(after), PageSize: c.size, After: after})
				if err != nil {
					return nil, nil, err
				}
				return refsOf(page.Items), page.Last, nil
			}, func(page int, got []favoriteRef) {
				if c.between != nil {
					c.between(p, page, got)
				}
			})
			if want := newestFavorites(c.seeds, c.types); !slices.Equal(got, want) {
				t.Fatalf("翻到的与应有的不同\n翻到 %d 部: %v\n应有 %d 部: %v", len(got), got, len(want), want)
			}
		})
	}
}

// 总数是全部条数, 不因为从中间接着取而变小; 按页码取 (别的服务与旧网关的取法) 与按位置取是同一个顺序。
func Test落库_收藏按位置取时总数不变(t *testing.T) {
	db := testdb.Open(t)
	at := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	seeds := make([]Favorite, 0, 30)
	for i := range 30 {
		seeds = append(seeds, Favorite{MediaType: mediatype.Movie, MediaID: int64(990500 + (i*7)%30), CreatedAt: at})
	}
	p := newFavoritePaging(t, db, seeds)
	list := func(req PageRequest) *Page {
		page, err := p.svc.List(context.Background(), p.user, nil, req)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	first := list(PageRequest{Page: 1, PageSize: 10})
	byPosition, byPage := list(PageRequest{Page: 1, PageSize: 10, After: first.Last}), list(PageRequest{Page: 2, PageSize: 10})
	if byPosition.Total != 30 || byPage.Total != 30 {
		t.Fatalf("总数应都是 30, 实际按位置 %d、按页码 %d", byPosition.Total, byPage.Total)
	}
	if !slices.Equal(refsOf(byPosition.Items), refsOf(byPage.Items)) {
		t.Fatalf("没有改动时第二页应相同\n按位置 %v\n按页码 %v", refsOf(byPosition.Items), refsOf(byPage.Items))
	}
}

// 收藏时间是 NULL 的行排在最后: 按位置翻也要翻得到。
func Test落库_没有收藏时间的排在最后(t *testing.T) {
	db := testdb.Open(t)
	at := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	p := newFavoritePaging(t, db, []Favorite{{MediaType: mediatype.Movie, MediaID: 990501, CreatedAt: at}, {MediaType: mediatype.Movie, MediaID: 990502, CreatedAt: at}})
	if err := db.Exec("INSERT INTO favorites (user_id, media_type, media_id, created_at) VALUES (?, 'movie', 990503, NULL)", p.user).Error; err != nil {
		t.Fatal(err)
	}
	first, err := p.svc.List(context.Background(), p.user, nil, PageRequest{Page: 1, PageSize: 2})
	if err != nil || first.Last == nil {
		t.Fatalf("第一页应有位置, 实际 %+v err=%v", first, err)
	}
	rest, err := p.svc.List(context.Background(), p.user, nil, PageRequest{PageSize: 2, After: first.Last})
	if err != nil || len(rest.Items) != 1 || rest.Items[0].MediaID != 990503 {
		t.Fatalf("第二页应是没有时间的那一条, 实际 %v err=%v", refsOf(rest.Items), err)
	}
	if rest.Last != nil {
		t.Fatalf("没有时间就说不出位置, 实际 %+v", rest.Last)
	}
}

// 游标可以被改成任何值: 位置不像列表给出来的就是请求错, ⛔ 不能查出内部错误, 也不能当成没给。
func Test落库_收藏翻页位置无效(t *testing.T) {
	db := testdb.Open(t)
	at := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	p := newFavoritePaging(t, db, []Favorite{{MediaType: mediatype.Movie, MediaID: 990501, CreatedAt: at}})
	list := func(after listposition.Row) (*Page, error) {
		return p.svc.List(context.Background(), p.user, nil, PageRequest{Page: 1, PageSize: 5, After: &after})
	}
	for name, after := range map[string]listposition.Row{
		"没有时间":      {ID: 9},
		"时间太早":      {At: time.Date(1, 1, 1, 0, 0, 1, 0, time.UTC), ID: 9},
		"时间到了库外":    {At: time.Date(9999, 12, 31, 23, 0, 0, 0, time.UTC), ID: 9},
		"没有记录 id":   {At: at},
		"记录 id 是负数": {At: at, ID: -1},
	} {
		if _, err := list(after); !errors.Is(err, ErrBadListPosition) {
			t.Errorf("%s: 应报 %v, 实际 %v", name, ErrBadListPosition, err)
		}
	}
	// 对照: 合法的位置照常取, 不要求那一条真的在列表里
	for _, late := range []time.Time{at.Add(time.Second), time.Date(9998, 12, 31, 23, 59, 59, 0, time.UTC)} {
		if page, err := list(listposition.Row{At: late, ID: 9}); err != nil || len(page.Items) != 1 {
			t.Fatalf("合法的位置 %v 应取到 1 条, 实际 %+v err=%v", late, page, err)
		}
	}
}

// noMediaInfo 不提供任何作品信息 —— 这组测试只关心收藏行本身。
type noMediaInfo struct{}

func (noMediaInfo) BatchGetByType(context.Context, string, []int64) (map[int64]*client.MediaInfo, error) {
	return map[int64]*client.MediaInfo{}, nil
}

// 接口层: 一页的 last 原样放进下一次的 after 就接得上; 离谱的位置报参数错误, ⛔ 不是内部错误。
func Test落库_收藏接口按位置翻页(t *testing.T) {
	db := testdb.Open(t)
	at := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	p := newFavoritePaging(t, db, []Favorite{{MediaType: mediatype.Movie, MediaID: 990501, CreatedAt: at}, {MediaType: mediatype.Movie, MediaID: 990502, CreatedAt: at}})
	list := func(msg *favoritev1.ListRequest) (*favoritev1.ListResponse, error) {
		req := connect.NewRequest(msg)
		req.Header().Set(MetadataKeyUserID, p.user.String())
		resp, err := NewAPI(p.svc, nil).List(context.Background(), req)
		if err != nil {
			return nil, err
		}
		return resp.Msg, nil
	}
	first, err := list(&favoritev1.ListRequest{Page: 1, PageSize: 1})
	if err != nil || len(first.GetPage().GetItems()) != 1 {
		t.Fatalf("第一页应有 1 条, 实际 %v err=%v", first, err)
	}
	if last, it := first.GetLast(), first.GetPage().GetItems()[0]; last.GetId() != it.GetId() || !last.GetCreatedAt().AsTime().Equal(at) {
		t.Fatalf("last 应是这一页最后一条的位置, 实际 %v", last)
	}
	second, err := list(&favoritev1.ListRequest{Page: 1, PageSize: 1, After: first.GetLast()})
	if err != nil || len(second.GetPage().GetItems()) != 1 || second.GetPage().GetItems()[0].GetMediaId() != 990501 {
		t.Fatalf("第二页应是 990501, 实际 %v err=%v", second, err)
	}
	if _, err := list(&favoritev1.ListRequest{PageSize: 1, After: &favoritev1.ListPosition{Id: 9}}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("位置缺时间应报 invalid_argument, 实际 %v", err)
	}
}

type favoriteRef struct {
	mediaType string
	mediaID   int64
}

type favoritePaging struct {
	t    *testing.T
	db   *gorm.DB
	svc  Service
	user binuuid.ID
}

// newFavoritePaging 一个新用户, 按 seeds 的顺序写进这些收藏 (记录 id 随写入顺序增大)。
func newFavoritePaging(t *testing.T, db *gorm.DB, seeds []Favorite) *favoritePaging {
	t.Helper()
	p := &favoritePaging{t: t, db: db, svc: NewService(NewRepository(db), noMediaInfo{}), user: newFavoriteTestUser(t, db)}
	for _, f := range seeds {
		f.UserID = p.user
		if err := db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func (p *favoritePaging) remove(refs []favoriteRef) {
	p.t.Helper()
	for _, m := range refs {
		if r, err := p.svc.Remove(context.Background(), p.user, m.mediaType, m.mediaID); err != nil || r.Unchanged {
			p.t.Fatalf("取消 %v 应生效, 实际 %+v err=%v", m, r, err)
		}
	}
}

func (p *favoritePaging) add(m favoriteRef) {
	p.t.Helper()
	if r, err := p.svc.Add(context.Background(), p.user, m.mediaType, m.mediaID); err != nil || r.Unchanged {
		p.t.Fatalf("收藏 %v 应生效, 实际 %+v err=%v", m, r, err)
	}
}

// pageNo 第一页是 1; 有位置时给一个翻过头的页码, 看了它就取不到东西。
func pageNo(after *listposition.Row) int {
	if after == nil {
		return 1
	}
	return 99
}

func refsOf(views []*FavoriteView) []favoriteRef {
	out := make([]favoriteRef, 0, len(views))
	for _, v := range views {
		out = append(out, favoriteRef{v.MediaType, v.MediaID})
	}
	return out
}

// newestFavorites 应有的顺序: 收藏时间倒序, 同一秒后写入 (seeds 里靠后) 的在前。
func newestFavorites(seeds []Favorite, types []string) []favoriteRef {
	kept := slices.Clone(seeds)
	slices.Reverse(kept)
	slices.SortStableFunc(kept, func(a, b Favorite) int { return cmp.Compare(b.CreatedAt.Unix(), a.CreatedAt.Unix()) })
	out := make([]favoriteRef, 0, len(kept))
	for _, f := range kept {
		if len(types) == 0 || slices.Contains(types, f.MediaType) {
			out = append(out, favoriteRef{f.MediaType, f.MediaID})
		}
	}
	return out
}
