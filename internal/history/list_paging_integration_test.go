package history

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	"gorm.io/gorm"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

// 落库测试: 观看历史一页一页翻, 翻页途中又播了、看完了几部, 剩下的一部不漏、一部不重。
// 期望的顺序由测试自己排 (播放时间倒序、后写入的在前), 不取自被测的查询。
func Test落库_历史按上一条翻页(t *testing.T) {
	db := openHistoryTestDB(t)
	base := time.Date(2026, 3, 1, 23, 59, 50, 0, time.UTC)
	// 60 部: 每 12 部是同一秒播的 (公开私密四种类型混着), 一页 5 部时每一页都切在同一秒中间
	types := []string{mediatype.Movie, mediatype.AV, mediatype.Anime, mediatype.Voice}
	seeded := make([]History, 0, 60)
	for i := range 60 {
		seeded = append(seeded, History{MediaType: types[i%4], MediaID: int64(990500 + (i*7)%60), Episode: 2, WatchDuration: 30, TotalDuration: 100, PlayedAt: base.Add(time.Duration(i/12) * time.Second)})
	}

	for _, c := range []struct {
		name   string
		seeds  []History
		filter ListFilter
		size   int
		// between 每翻完一整页做一次 (page 从 1 起, got = 这一页, rest = 应有的顺序里还没翻到的)
		between func(p *historyPaging, page int, got, rest []historyRef)
	}{
		{"中途不动", seeded, ListFilter{}, 5, nil},
		{"中途不动, 一页 20", seeded, ListFilter{}, 20, nil},
		{"又播了翻到过的三部", seeded, ListFilter{}, 5, func(p *historyPaging, _ int, got, _ []historyRef) { p.replay(got[:3]) }},
		{"又播了这一页的最后一部", seeded, ListFilter{}, 5, func(p *historyPaging, _ int, got, _ []historyRef) { p.replay(got[4:]) }},
		{"又播了还没翻到的两部", seeded, ListFilter{}, 5, func(p *historyPaging, _ int, _, rest []historyRef) {
			if len(rest) > 7 {
				p.replay([]historyRef{rest[0], rest[7]})
				p.leave(rest[0], rest[7])
			}
		}},
		{"播了没看过的两部", seeded, ListFilter{}, 5, func(p *historyPaging, page int, _, _ []historyRef) {
			p.replay([]historyRef{{mediatype.Movie, int64(991000 + page*10)}, {mediatype.AV, int64(991001 + page*10)}})
		}},
		{"只看公开的两类", seeded, ListFilter{MediaTypes: []string{mediatype.Movie, mediatype.Anime}}, 5, func(p *historyPaging, _ int, got, _ []historyRef) { p.replay(got[1:3]) }},
		{"只看私密的两类", seeded, ListFilter{MediaTypes: []string{mediatype.AV, mediatype.Voice}}, 5, func(p *historyPaging, _ int, got, _ []historyRef) { p.replay(got[1:3]) }},
		{"没看完的: 每页看完三部", seeded, ListFilter{UnfinishedOnly: true}, 5, func(p *historyPaging, _ int, got, _ []historyRef) { p.finish(got[2:]) }},
		{"没看完的: 看完还没翻到的一部", seeded, ListFilter{UnfinishedOnly: true}, 5, func(p *historyPaging, _ int, _, rest []historyRef) {
			if len(rest) > 2 {
				p.finish(rest[2:3])
				p.leave(rest[2])
			}
		}},
		{"恰好整页", seeded[:10], ListFilter{}, 5, nil},
		{"一部", seeded[:1], ListFilter{}, 5, nil},
		{"空的", nil, ListFilter{}, 5, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newHistoryPaging(t, db, c.seeds)
			want := newestPlayed(c.seeds, c.filter.MediaTypes)
			seen := 0
			got := testdb.WalkPages(t, c.size, len(c.seeds)+2, func(after *listposition.Row) ([]historyRef, *listposition.Row, error) {
				// 网关把页码与位置一起给; 有位置时不该看页码
				page, err := p.svc.List(context.Background(), p.user, c.filter, PageRequest{Page: pageNo(after), PageSize: c.size, After: after})
				if err != nil {
					return nil, nil, err
				}
				for _, it := range page.Items {
					if it.Episode != 2 {
						t.Fatalf("%s/%d 应是最近播放的第 2 集, 实际第 %d 集", it.MediaType, it.MediaID, it.Episode)
					}
				}
				return playedRefs(page.Items), page.Last, nil
			}, func(page int, got []historyRef) {
				seen += len(got)
				if c.between != nil {
					rest := slices.DeleteFunc(slices.Clone(want), func(m historyRef) bool { return p.left[m] })
					c.between(p, page, got, rest[seen:])
				}
			})
			want = slices.DeleteFunc(want, func(m historyRef) bool { return p.left[m] })
			if !slices.Equal(got, want) {
				t.Fatalf("翻到的与应有的不同\n翻到 %d 部: %v\n应有 %d 部: %v", len(got), got, len(want), want)
			}
		})
	}
}

// 播放时间是 NULL 的行排在最后: 按位置翻也要翻得到; 总数是全部条数。
func Test落库_没有播放时间的排在最后(t *testing.T) {
	db := openHistoryTestDB(t)
	at := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	p := newHistoryPaging(t, db, []History{
		{MediaType: mediatype.Movie, MediaID: 990501, Episode: 2, PlayedAt: at}, {MediaType: mediatype.Movie, MediaID: 990502, Episode: 2, PlayedAt: at},
	})
	if err := db.Exec("INSERT INTO history (user_id, media_type, media_id, episode, played_at) VALUES (?, 'movie', 990503, 1, NULL)", p.user).Error; err != nil {
		t.Fatal(err)
	}
	first, err := p.svc.List(context.Background(), p.user, ListFilter{}, PageRequest{Page: 1, PageSize: 2})
	if err != nil || first.Last == nil {
		t.Fatalf("第一页应有位置, 实际 %+v err=%v", first, err)
	}
	rest, err := p.svc.List(context.Background(), p.user, ListFilter{}, PageRequest{PageSize: 2, After: first.Last})
	if err != nil || len(rest.Items) != 1 || rest.Items[0].MediaID != 990503 || rest.Total != 3 {
		t.Fatalf("第二页应是没有时间的那一条、总数 3, 实际 %v 总数 %d err=%v", playedRefs(rest.Items), rest.Total, err)
	}
	if rest.Last != nil {
		t.Fatalf("没有时间就说不出位置, 实际 %+v", rest.Last)
	}
}

// 游标可以被改成任何值: 位置不像列表给出来的就是请求错, ⛔ 不能查出内部错误, 也不能当成没给。
func Test历史翻页位置无效(t *testing.T) {
	svc := NewService(newMemRepo(), emptyMediaClient{}, nil)
	at := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for name, after := range map[string]listposition.Row{
		"没有时间":      {ID: 9},
		"时间太早":      {At: time.Date(1, 1, 1, 0, 0, 1, 0, time.UTC), ID: 9},
		"时间到了库外":    {At: time.Date(9999, 12, 31, 23, 0, 0, 0, time.UTC), ID: 9},
		"没有记录 id":   {At: at},
		"记录 id 是负数": {At: at, ID: -1},
	} {
		if _, err := svc.List(context.Background(), uid(t), ListFilter{}, PageRequest{Page: 1, PageSize: 5, After: &after}); !errors.Is(err, ErrBadListPosition) {
			t.Errorf("%s: 应报 %v, 实际 %v", name, ErrBadListPosition, err)
		}
	}
	if _, err := svc.List(context.Background(), uid(t), ListFilter{}, PageRequest{Page: 1, PageSize: 5, After: &listposition.Row{At: at, ID: 9}}); err != nil {
		t.Fatalf("对照: 合法的位置应照常取, 实际 %v", err)
	}
}

// 接口层: 一页的 last 原样放进下一次的 after 就接得上; 离谱的位置报参数错误, ⛔ 不是内部错误。
func Test落库_历史接口按位置翻页(t *testing.T) {
	db := openHistoryTestDB(t)
	at := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	p := newHistoryPaging(t, db, []History{{MediaType: mediatype.Movie, MediaID: 990501, Episode: 2, PlayedAt: at}, {MediaType: mediatype.Movie, MediaID: 990502, Episode: 2, PlayedAt: at}})
	list := func(msg *historyv1.ListRequest) (*historyv1.ListResponse, error) {
		req := connect.NewRequest(msg)
		req.Header().Set(MetadataKeyUserID, p.user.String())
		resp, err := NewAPI(p.svc).List(context.Background(), req)
		if err != nil {
			return nil, err
		}
		return resp.Msg, nil
	}
	first, err := list(&historyv1.ListRequest{Page: 1, PageSize: 1})
	if err != nil || len(first.GetPage().GetItems()) != 1 {
		t.Fatalf("第一页应有 1 条, 实际 %v err=%v", first, err)
	}
	if last, it := first.GetLast(), first.GetPage().GetItems()[0]; last.GetId() != it.GetId() || !last.GetPlayedAt().AsTime().Equal(at) {
		t.Fatalf("last 应是这一页最后一条的位置, 实际 %v", last)
	}
	second, err := list(&historyv1.ListRequest{Page: 1, PageSize: 1, After: first.GetLast()})
	if err != nil || len(second.GetPage().GetItems()) != 1 || second.GetPage().GetItems()[0].GetMediaId() != 990501 {
		t.Fatalf("第二页应是 990501, 实际 %v err=%v", second, err)
	}
	if _, err := list(&historyv1.ListRequest{PageSize: 1, After: &historyv1.ListPosition{Id: 9}}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("位置缺时间应报 invalid_argument, 实际 %v", err)
	}
}

type historyRef struct {
	mediaType string
	mediaID   int64
}

type historyPaging struct {
	t    *testing.T
	svc  Service
	user binuuid.ID
	// left 翻页途中离开了后面各页的作品 (还没翻到就又播了、看完了)
	left map[historyRef]bool
}

// newHistoryPaging 一个新用户, 按 seeds 的顺序写进这些记录 (记录 id 随写入顺序增大);
// 每部另有一条更早的第 1 集, 列表里不该出现它。
func newHistoryPaging(t *testing.T, db *gorm.DB, seeds []History) *historyPaging {
	t.Helper()
	p := &historyPaging{t: t, svc: NewService(NewRepository(db), emptyMediaClient{}, nil), user: newHistoryTestUser(t, db), left: map[historyRef]bool{}}
	for _, h := range seeds {
		h.UserID = p.user
		older := h
		older.Episode, older.PlayedAt = 1, h.PlayedAt.Add(-90*time.Second)
		for _, row := range []History{older, h} {
			if err := db.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	return p
}

func (p *historyPaging) replay(refs []historyRef) {
	p.t.Helper()
	for _, m := range refs {
		if err := p.svc.RecordPlay(context.Background(), p.user, m.mediaType, m.mediaID, 2); err != nil {
			p.t.Fatal(err)
		}
	}
}

func (p *historyPaging) finish(refs []historyRef) {
	p.t.Helper()
	for _, m := range refs {
		if r, err := p.svc.UpdateProgress(context.Background(), p.user, m.mediaType, m.mediaID, 2, 100, 100); err != nil || !r.IsCompleted {
			p.t.Fatalf("%v 应看完, 实际 %+v err=%v", m, r, err)
		}
	}
}

func (p *historyPaging) leave(refs ...historyRef) {
	for _, m := range refs {
		p.left[m] = true
	}
}

// pageNo 第一页是 1; 有位置时给一个翻过头的页码, 看了它就取不到东西。
func pageNo(after *listposition.Row) int {
	if after == nil {
		return 1
	}
	return 99
}

func playedRefs(views []*HistoryView) []historyRef {
	out := make([]historyRef, 0, len(views))
	for _, v := range views {
		out = append(out, historyRef{v.MediaType, v.MediaID})
	}
	return out
}

// newestPlayed 应有的顺序: 播放时间倒序, 同一秒后写入 (seeds 里靠后) 的在前。
func newestPlayed(seeds []History, types []string) []historyRef {
	kept := slices.Clone(seeds)
	slices.Reverse(kept)
	slices.SortStableFunc(kept, func(a, b History) int { return cmp.Compare(b.PlayedAt.Unix(), a.PlayedAt.Unix()) })
	out := make([]historyRef, 0, len(kept))
	for _, h := range kept {
		if len(types) == 0 || slices.Contains(types, h.MediaType) {
			out = append(out, historyRef{h.MediaType, h.MediaID})
		}
	}
	return out
}
