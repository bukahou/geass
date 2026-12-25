package library

import (
	"cmp"
	"context"
	"encoding/base64"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// pagedLibrary 一张片单 (在追列表也用这一份), 成员可以在两次取数之间增减。knowsPosition=false 是还不认识位置的旧版本: 不看 after, 也不给 last。
type pagedLibrary struct {
	libraryv1connect.LibraryServiceClient
	items         []pagedItem
	knowsPosition bool
	sawAfter      bool
}

type pagedItem struct {
	at time.Time
	id int64
}

// slice 取一页 (时间倒序、作品 id); from = 上一页最后一部的位置, 没有为 nil。
func (l *pagedLibrary) slice(page, size int32, from *pagedItem) (out []pagedItem, last *pagedItem) {
	slices.SortFunc(l.items, func(a, b pagedItem) int { return cmp.Or(b.at.Compare(a.at), cmp.Compare(a.id, b.id)) })
	l.sawAfter = from != nil
	skip := int((page - 1) * size)
	if l.knowsPosition && from != nil {
		skip = 0
		for _, it := range l.items {
			if it.at.After(from.at) || it.at.Equal(from.at) && it.id <= from.id {
				skip++
			}
		}
	}
	skip = min(skip, len(l.items))
	out = l.items[skip:min(skip+int(size), len(l.items))]
	if l.knowsPosition && len(out) > 0 {
		last = &out[len(out)-1]
	}
	return out, last
}

func (l *pagedLibrary) GetCollection(_ context.Context, r *connect.Request[libraryv1.GetCollectionRequest]) (*connect.Response[libraryv1.GetCollectionResponse], error) {
	var from *pagedItem
	if a := r.Msg.GetAfter(); a != nil {
		from = &pagedItem{at: a.GetAddedAt().AsTime(), id: a.GetMedia().GetMediaId()}
	}
	items, last := l.slice(r.Msg.GetPage(), r.Msg.GetPageSize(), from)
	out := &libraryv1.GetCollectionResponse{Collection: &libraryv1.Collection{Id: r.Msg.GetId(), Name: "片单", ItemCount: int32(len(l.items))}, Total: int64(len(l.items))}
	for _, it := range items {
		out.Items = append(out.Items, &libraryv1.MediaRef{MediaType: "anime", MediaId: it.id})
	}
	if last != nil {
		out.Last = &libraryv1.CollectionItemPosition{AddedAt: timestamppb.New(last.at), Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: last.id}}
	}
	return connect.NewResponse(out), nil
}

func (l *pagedLibrary) ListFollows(_ context.Context, r *connect.Request[libraryv1.ListFollowsRequest]) (*connect.Response[libraryv1.ListFollowsResponse], error) {
	var from *pagedItem
	if a := r.Msg.GetAfter(); a != nil {
		from = &pagedItem{at: a.GetSince().AsTime(), id: a.GetMedia().GetMediaId()}
	}
	items, last := l.slice(r.Msg.GetPage(), r.Msg.GetPageSize(), from)
	out := &libraryv1.ListFollowsResponse{Total: int64(len(l.items))}
	for _, it := range items {
		out.Items = append(out.Items, &libraryv1.Follow{Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: it.id}, Since: timestamppb.New(it.at)})
	}
	if last != nil {
		out.Last = &libraryv1.FollowPosition{Since: timestamppb.New(last.at), Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: last.id}}
	}
	return connect.NewResponse(out), nil
}

func (l *pagedLibrary) remove(ids []int64) {
	l.items = slices.DeleteFunc(l.items, func(it pagedItem) bool { return slices.Contains(ids, it.id) })
}

// anyAnime 要几部就给几部卡片。
type anyAnime struct {
	animev1connect.AnimeServiceClient
}

func (anyAnime) ListByIDs(_ context.Context, r *connect.Request[animev1.ListByIDsRequest]) (*connect.Response[animev1.ListByIDsResponse], error) {
	out := &animev1.ListByIDsResponse{}
	for _, id := range r.Msg.GetIds() {
		out.Items = append(out.Items, &animev1.Anime{Id: id})
	}
	return connect.NewResponse(out), nil
}

func newPagedLibrary(n int) *pagedLibrary {
	l := &pagedLibrary{knowsPosition: true}
	for i := range n {
		// 每 7 部同一时刻
		l.items = append(l.items, pagedItem{at: time.Date(2026, 3, 1, 0, 0, 30-i/7, 0, time.UTC), id: int64(i + 1)})
	}
	return l
}

// getPage 取一页: 给出这一页的作品 id 与下一页的游标。
type getPage func(t *testing.T, l *pagedLibrary, limit int, cursor *string) ([]int64, *string)

func getCollectionPage(t *testing.T, l *pagedLibrary, limit int, cursor *string) ([]int64, *string) {
	t.Helper()
	h := NewHandler(l, &client.MediaClients{Anime: anyAnime{}})
	r, err := h.GetCollection(context.Background(), api.GetCollectionRequestObject{Id: 1, Params: api.GetCollectionParams{Limit: &limit, Cursor: cursor}})
	if err != nil {
		t.Fatalf("取一页失败: %v", err)
	}
	d := r.(api.GetCollection200JSONResponse)
	return cardIDs(d.Items), d.NextCursor
}

func getFollowPage(t *testing.T, l *pagedLibrary, limit int, cursor *string) ([]int64, *string) {
	t.Helper()
	h := NewHandler(l, &client.MediaClients{Anime: anyAnime{}})
	r, err := h.ListFollows(context.Background(), api.ListFollowsRequestObject{Params: api.ListFollowsParams{Limit: &limit, Cursor: cursor}})
	if err != nil {
		t.Fatalf("取一页失败: %v", err)
	}
	d := r.(api.ListFollows200JSONResponse)
	if d.Total == nil || *d.Total != len(l.items) {
		t.Fatalf("总数应是 %d, 实际 %v", len(l.items), d.Total)
	}
	return cardIDs(d.Items), d.NextCursor
}

func cardIDs(cards []api.MediaCard) []int64 {
	ids := make([]int64, 0, len(cards))
	for _, c := range cards {
		ids = append(ids, c.MediaId)
	}
	return ids
}

// onBothLists 片单与在追各跑一遍: 两个接口的翻页是同一套。
func onBothLists(t *testing.T, run func(t *testing.T, getPage getPage)) {
	t.Run("片单", func(t *testing.T) { run(t, getCollectionPage) })
	t.Run("在追", func(t *testing.T) { run(t, getFollowPage) })
}

func idsUpTo(n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = int64(i + 1)
	}
	return out
}

// 48 部一页 40, 在第一页上移出 3 部再取下一页: 剩下的 8 部一部不漏。
func Test翻页_移出后不漏(t *testing.T) {
	onBothLists(t, func(t *testing.T, getPage getPage) {
		l := newPagedLibrary(48)
		first, next := getPage(t, l, 40, nil)
		if len(first) != 40 || next == nil {
			t.Fatalf("第一页应 40 部且有下一页, 实际 %d 部 next=%v", len(first), next)
		}
		l.remove([]int64{2, 17, 40}) // 40 = 这一页的最后一部
		rest, end := getPage(t, l, 40, next)
		if !slices.Equal(rest, idsUpTo(48)[40:]) || end != nil {
			t.Fatalf("第二页应是 41–48 且没有下一页, 实际 %v next=%v", rest, end)
		}
		if !l.sawAfter {
			t.Fatal("取第二页时没有把位置交给下游")
		}
	})
}

// 逐个服务换新时, 每一页都可能由旧 library 答: 片单没有变动时照样翻得完, 不漏不重不报错。
func Test翻页_新旧library交替(t *testing.T) {
	onBothLists(t, func(t *testing.T, getPage getPage) {
		for name, knows := range map[string]func(page int) bool{
			"一直是旧的":  func(int) bool { return false },
			"新旧交替":   func(p int) bool { return p%2 == 1 },
			"旧新交替":   func(p int) bool { return p%2 == 0 },
			"翻到一半换新": func(p int) bool { return p > 3 },
			"翻到一半退回": func(p int) bool { return p <= 3 },
		} {
			t.Run(name, func(t *testing.T) {
				l := newPagedLibrary(48)
				var got []int64
				var cursor *string
				for page := 1; ; page++ {
					if page > 12 {
						t.Fatal("翻不完")
					}
					l.knowsPosition = knows(page)
					ids, next := getPage(t, l, 5, cursor)
					got = append(got, ids...)
					if cursor = next; cursor == nil {
						break
					}
				}
				if !slices.Equal(got, idsUpTo(48)) {
					t.Fatalf("应按顺序翻到 1–48, 实际 %v", got)
				}
			})
		}
	})
}

// 换新之后客户端手里还拿着只有 offset 的旧游标: 照旧能翻, 从下一页起就带上位置。
func Test翻页_旧游标照收(t *testing.T) {
	onBothLists(t, func(t *testing.T, getPage getPage) {
		l := newPagedLibrary(48)
		old := shared.EncodeOffsetCursor(10)
		ids, next := getPage(t, l, 10, &old)
		if !slices.Equal(ids, idsUpTo(20)[10:]) || next == nil {
			t.Fatalf("旧游标应从第 11 部起, 实际 %v", ids)
		}
		l.remove([]int64{11, 12, 13})
		if ids, _ = getPage(t, l, 10, next); !slices.Equal(ids, idsUpTo(30)[20:]) {
			t.Fatalf("旧游标的下一页起应按位置翻, 实际 %v", ids)
		}
		// 反过来: 新网关发出的游标被转到旧网关上, 旧网关只读 offset (DecodeOffsetCursor 就是它的读法)
		_, fresh := getPage(t, l, 10, nil)
		if off := shared.DecodeOffsetCursor(*fresh); off != 10 {
			t.Fatalf("带位置的游标里 offset 应是 10, 实际 %d", off)
		}
	})
}

// 内置片单 (下游不给位置) 的游标与以前逐字相同。
func Test翻页_没有位置时游标不变(t *testing.T) {
	onBothLists(t, func(t *testing.T, getPage getPage) {
		l := newPagedLibrary(48)
		l.knowsPosition = false
		_, next := getPage(t, l, 5, nil)
		if next == nil || *next != base64.RawURLEncoding.EncodeToString([]byte(`{"o":5}`)) {
			t.Fatalf("应是只带 offset 的游标, 实际 %v", next)
		}
		l.knowsPosition = true
		if _, next = getPage(t, l, 5, nil); next == nil || *next == base64.RawURLEncoding.EncodeToString([]byte(`{"o":5}`)) {
			t.Fatal("对照: 下游给了位置时游标里应有位置")
		}
	})
}

// 乱改的游标: 位置残缺的按 offset 处理, 解不开的从头开始, 都不报错。
func Test翻页_乱改的游标(t *testing.T) {
	onBothLists(t, func(t *testing.T, getPage getPage) {
		enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
		for name, c := range map[string]struct {
			cursor string
			first  int64
		}{
			"不是 base64":      {"%%%", 1},
			"不是 JSON":        {enc("hello"), 1},
			"类型不对":           {enc(`{"o":"5"}`), 1},
			"offset 离谱":      {enc(`{"o":99999999999}`), 1},
			"只有时间":           {enc(`{"o":5,"k":"2026-03-01T00:00:30Z"}`), 6},
			"时间不是时间":         {enc(`{"o":5,"k":"昨天","t":"anime","i":3}`), 6},
			"没有作品 id":        {enc(`{"o":5,"k":"2026-03-01T00:00:30Z","t":"anime"}`), 6},
			"位置齐全、没有 offset": {enc(`{"k":"2026-03-01T00:00:30Z","t":"anime","i":3}`), 4},
		} {
			l := newPagedLibrary(48)
			if ids, _ := getPage(t, l, 5, &c.cursor); len(ids) != 5 || ids[0] != c.first {
				t.Errorf("%s: 应从 %d 起取 5 部, 实际 %v", name, c.first, ids)
			}
		}
	})
}
