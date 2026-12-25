package me

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 收藏、观看历史、接着看: 翻页途中列表变了 (取消、又播了、看完了) 不漏不重;
// 逐个服务换新时新旧版本怎么搭配都翻得完。

// pagedRow 下游列表里的一行; 作品 id 与记录 id 相同。
type pagedRow struct {
	id int64
	at time.Time
}

// pagedList 下游的一份列表 (时间倒序、同一时刻按 id 倒序), 可以在两次取数之间改动。
// knowsPosition=false 是还不认识位置的旧版本: 不看 after, 也不给 last。
type pagedList struct {
	rows          []pagedRow
	knowsPosition bool
	sawAfter      bool
}

func (l *pagedList) slice(page, size int32, after *pagedRow) (out []pagedRow, last *pagedRow) {
	slices.SortFunc(l.rows, func(a, b pagedRow) int {
		if c := b.at.Compare(a.at); c != 0 {
			return c
		}
		return int(b.id - a.id)
	})
	l.sawAfter = after != nil
	from := int((page - 1) * size)
	if l.knowsPosition && after != nil {
		from = 0
		for _, r := range l.rows {
			if r.at.After(after.at) || r.at.Equal(after.at) && r.id >= after.id {
				from++
			}
		}
	}
	from = min(from, len(l.rows))
	out = l.rows[from:min(from+int(size), len(l.rows))]
	if l.knowsPosition && len(out) > 0 {
		last = &out[len(out)-1]
	}
	return out, last
}

func (l *pagedList) remove(ids ...int64) {
	l.rows = slices.DeleteFunc(l.rows, func(r pagedRow) bool { return slices.Contains(ids, r.id) })
}

// touch 排到最前 (又播了一次); 列表里没有的就新加进来。
func (l *pagedList) touch(ids ...int64) {
	l.remove(ids...)
	for _, id := range ids {
		l.rows = append(l.rows, pagedRow{id: id, at: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)})
	}
}

// newPagedList n 项, 每 7 项同一时刻。
func newPagedList(n int) *pagedList {
	l := &pagedList{knowsPosition: true}
	for i := range n {
		l.rows = append(l.rows, pagedRow{id: int64(i + 1), at: time.Date(2026, 3, 1, 0, 0, i/7, 0, time.UTC)})
	}
	return l
}

// order 现在的顺序。
func (l *pagedList) order() []int64 {
	rows, _ := l.slice(1, int32(len(l.rows)), nil)
	return idsOf(rows)
}

func idsOf(rows []pagedRow) []int64 {
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.id)
	}
	return out
}

type pagedFavorite struct {
	*fakeFavorite
	*pagedList
}

func (f pagedFavorite) List(_ context.Context, r *connect.Request[favoritev1.ListRequest]) (*connect.Response[favoritev1.ListResponse], error) {
	var after *pagedRow
	if a := r.Msg.GetAfter(); a != nil {
		after = &pagedRow{id: a.GetId(), at: a.GetCreatedAt().AsTime()}
	}
	rows, last := f.slice(r.Msg.GetPage(), r.Msg.GetPageSize(), after)
	page := &favoritev1.Page{Total: int64(len(f.rows))}
	for _, row := range rows {
		page.Items = append(page.Items, &favoritev1.FavoriteItem{Id: row.id, MediaType: "movie", MediaId: row.id, MediaInfo: &favoritev1.MediaInfo{Id: row.id, MediaType: "movie"}})
	}
	out := &favoritev1.ListResponse{Page: page}
	if last != nil {
		out.Last = &favoritev1.ListPosition{CreatedAt: timestamppb.New(last.at), Id: last.id}
	}
	return connect.NewResponse(out), nil
}

type pagedHistory struct {
	*fakeHistory
	*pagedList
}

func (h pagedHistory) List(_ context.Context, r *connect.Request[historyv1.ListRequest]) (*connect.Response[historyv1.ListResponse], error) {
	var after *pagedRow
	if a := r.Msg.GetAfter(); a != nil {
		after = &pagedRow{id: a.GetId(), at: a.GetPlayedAt().AsTime()}
	}
	rows, last := h.slice(r.Msg.GetPage(), r.Msg.GetPageSize(), after)
	page := &historyv1.Page{Total: int64(len(h.rows))}
	for _, row := range rows {
		page.Items = append(page.Items, &historyv1.HistoryItem{Id: row.id, MediaType: "movie", MediaId: row.id, Episode: 1, MediaInfo: &historyv1.MediaInfo{Id: row.id, MediaType: "movie"}})
	}
	out := &historyv1.ListResponse{Page: page}
	if last != nil {
		out.Last = &historyv1.ListPosition{PlayedAt: timestamppb.New(last.at), Id: last.id}
	}
	return connect.NewResponse(out), nil
}

// pagedEndpoints 三个接口取一页: 给出这一页的作品 id 与下一页的游标。
var pagedEndpoints = map[string]func(t *testing.T, l *pagedList, limit int, cursor *string) ([]int64, *string){
	"收藏": func(t *testing.T, l *pagedList, limit int, cursor *string) ([]int64, *string) {
		h := NewHandler(nil, pagedFavorite{&fakeFavorite{}, l}, nil)
		r, err := h.ListFavorites(context.Background(), api.ListFavoritesRequestObject{Params: api.ListFavoritesParams{Limit: &limit, Cursor: cursor}})
		if err != nil {
			t.Fatal(err)
		}
		d := r.(api.ListFavorites200JSONResponse)
		if d.Total == nil || *d.Total != len(l.rows) {
			t.Fatalf("总数应是 %d, 实际 %v", len(l.rows), d.Total)
		}
		ids := make([]int64, 0, len(d.Items))
		for _, c := range d.Items {
			ids = append(ids, c.MediaId)
		}
		return ids, d.NextCursor
	},
	"观看历史": func(t *testing.T, l *pagedList, limit int, cursor *string) ([]int64, *string) {
		h := NewHandler(pagedHistory{&fakeHistory{}, l}, nil, nil)
		r, err := h.ListHistory(context.Background(), api.ListHistoryRequestObject{Params: api.ListHistoryParams{Limit: &limit, Cursor: cursor}})
		if err != nil {
			t.Fatal(err)
		}
		d := r.(api.ListHistory200JSONResponse)
		return playedIDs(d.Items), d.NextCursor
	},
	"接着看": func(t *testing.T, l *pagedList, limit int, cursor *string) ([]int64, *string) {
		h := NewHandler(pagedHistory{&fakeHistory{}, l}, nil, nil)
		r, err := h.ListContinueWatching(context.Background(), api.ListContinueWatchingRequestObject{Params: api.ListContinueWatchingParams{Limit: &limit, Cursor: cursor}})
		if err != nil {
			t.Fatal(err)
		}
		d := r.(api.ListContinueWatching200JSONResponse)
		return playedIDs(d.Items), d.NextCursor
	},
}

func playedIDs(items []api.PlayState) []int64 {
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.MediaId)
	}
	return ids
}

func eachPagedEndpoint(t *testing.T, run func(t *testing.T, get func(l *pagedList, limit int, cursor *string) ([]int64, *string))) {
	for name, fetch := range pagedEndpoints {
		t.Run(name, func(t *testing.T) {
			run(t, func(l *pagedList, limit int, cursor *string) ([]int64, *string) { return fetch(t, l, limit, cursor) })
		})
	}
}

// 60 项一页 20, 每翻一页离开 3 项 (其中一项是这一页的最后一项), 又有 2 项排到最前: 剩下的一项不漏、一项不重。
func Test翻页_途中变了不漏不重(t *testing.T) {
	eachPagedEndpoint(t, func(t *testing.T, get func(*pagedList, int, *string) ([]int64, *string)) {
		l := newPagedList(60)
		want := l.order()
		var got []int64
		var cursor *string
		for page := 1; ; page++ {
			if page > 5 {
				t.Fatal("翻不完")
			}
			ids, next := get(l, 20, cursor)
			got = append(got, ids...)
			if page > 1 && !l.sawAfter {
				t.Fatalf("取第 %d 页时没有把位置交给下游", page)
			}
			if cursor = next; cursor == nil {
				break
			}
			l.remove(ids[1], ids[7], ids[19])
			l.touch(ids[3], int64(1000+page))
		}
		if !slices.Equal(got, want) {
			t.Fatalf("应翻到原来的 60 项\n实际 %d 项: %v\n应有: %v", len(got), got, want)
		}
	})
}

// 逐个服务换新时, 每一页都可能由旧下游答: 列表没有变动时照样翻得完, 不漏不重不报错。
func Test翻页_新旧下游交替(t *testing.T) {
	for name, knows := range map[string]func(page int) bool{
		"一直是旧的":  func(int) bool { return false },
		"新旧交替":   func(p int) bool { return p%2 == 1 },
		"旧新交替":   func(p int) bool { return p%2 == 0 },
		"翻到一半换新": func(p int) bool { return p > 3 },
		"翻到一半退回": func(p int) bool { return p <= 3 },
	} {
		t.Run(name, func(t *testing.T) {
			eachPagedEndpoint(t, func(t *testing.T, get func(*pagedList, int, *string) ([]int64, *string)) {
				l := newPagedList(48)
				var got []int64
				var cursor *string
				for page := 1; ; page++ {
					if page > 12 {
						t.Fatal("翻不完")
					}
					l.knowsPosition = knows(page)
					ids, next := get(l, 5, cursor)
					got = append(got, ids...)
					if cursor = next; cursor == nil {
						break
					}
				}
				if !slices.Equal(got, l.order()) {
					t.Fatalf("应按顺序翻到全部 48 项, 实际 %v", got)
				}
			})
		})
	}
}

// 换新之后客户端手里还拿着只有 offset 的旧游标: 照旧能翻, 从下一页起就带上位置。
// 反过来, 新网关发出的游标被转到旧网关上: 旧网关只读 offset (DecodeOffsetCursor 就是它的读法)。
func Test翻页_旧游标照收(t *testing.T) {
	eachPagedEndpoint(t, func(t *testing.T, get func(*pagedList, int, *string) ([]int64, *string)) {
		l := newPagedList(48)
		want := l.order()
		old := shared.EncodeOffsetCursor(10)
		ids, next := get(l, 10, &old)
		if !slices.Equal(ids, want[10:20]) || next == nil {
			t.Fatalf("旧游标应从第 11 项起, 实际 %v", ids)
		}
		if off := shared.DecodeOffsetCursor(*next); off != 20 {
			t.Fatalf("带位置的游标里 offset 应是 20, 实际 %d", off)
		}
		l.remove(ids[:3]...)
		if ids, _ = get(l, 10, next); !slices.Equal(ids, want[20:30]) {
			t.Fatalf("旧游标的下一页起应按位置翻, 实际 %v", ids)
		}
	})
}

// 下游还没换新 (不给位置) 时, 游标与以前逐字相同; 对照: 换新之后不同。
func Test翻页_下游没给位置时游标不变(t *testing.T) {
	eachPagedEndpoint(t, func(t *testing.T, get func(*pagedList, int, *string) ([]int64, *string)) {
		before := base64.RawURLEncoding.EncodeToString([]byte(`{"o":5}`))
		l := newPagedList(48)
		l.knowsPosition = false
		if _, next := get(l, 5, nil); next == nil || *next != before {
			t.Fatalf("应是只带 offset 的游标, 实际 %v", next)
		}
		l.knowsPosition = true
		if _, next := get(l, 5, nil); next == nil || *next == before {
			t.Fatal("对照: 下游给了位置时游标里应有位置")
		}
	})
}

// 恰好整页: 最后一页是空的、没有下一页; 空列表只有一页空的。
func Test翻页_恰好整页与空列表(t *testing.T) {
	eachPagedEndpoint(t, func(t *testing.T, get func(*pagedList, int, *string) ([]int64, *string)) {
		l := newPagedList(10)
		_, next := get(l, 10, nil)
		if next == nil {
			t.Fatal("拿满了就应有下一页的游标")
		}
		if ids, end := get(l, 10, next); len(ids) != 0 || end != nil {
			t.Fatalf("第二页应是空的、没有下一页, 实际 %v %v", ids, end)
		}
		if ids, end := get(newPagedList(0), 10, nil); len(ids) != 0 || end != nil {
			t.Fatalf("空列表应没有下一页, 实际 %v %v", ids, end)
		}
	})
}

// 乱改的游标: 位置残缺的按 offset 处理, 解不开的从头开始, 都不报错 (值离谱的由下游判, 见 history / favorite 的测试)。
func Test翻页_乱改的游标(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	eachPagedEndpoint(t, func(t *testing.T, get func(*pagedList, int, *string) ([]int64, *string)) {
		sorted, _ := newPagedList(48).slice(1, 48, nil)
		order, third := idsOf(sorted), sorted[2]
		at := third.at.Format(time.RFC3339Nano)
		for name, c := range map[string]struct {
			cursor string
			first  int64
		}{
			"不是 base64":      {"%%%", order[0]},
			"不是 JSON":        {enc("hello"), order[0]},
			"记录 id 是字符串":     {enc(`{"o":5,"k":"` + at + `","r":"3"}`), order[0]},
			"offset 离谱":      {enc(`{"o":99999999999}`), order[0]},
			"只有时间":           {enc(`{"o":5,"k":"` + at + `"}`), order[5]},
			"时间不是时间":         {enc(`{"o":5,"k":"昨天","r":3}`), order[5]},
			"没有时间":           {enc(`{"o":5,"r":3}`), order[5]},
			"片单的位置":          {enc(`{"o":5,"k":"` + at + `","t":"anime","i":3}`), order[5]},
			"位置齐全、没有 offset": {enc(fmt.Sprintf(`{"k":"%s","r":%d}`, at, third.id)), order[3]},
		} {
			if ids, _ := get(newPagedList(48), 5, &c.cursor); len(ids) != 5 || ids[0] != c.first {
				t.Errorf("%s: 应从 %d 起取 5 项, 实际 %v", name, c.first, ids)
			}
		}
	})
}
