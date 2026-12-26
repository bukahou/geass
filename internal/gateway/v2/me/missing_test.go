package me

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 一条收藏 / 历史的三种样子: 取到了、作品已从片库删掉、这次没取到作品信息。
func fetchedFav(id int64, mt string) *favoritev1.FavoriteItem {
	return &favoritev1.FavoriteItem{MediaId: id, MediaType: mt, MediaInfo: &favoritev1.MediaInfo{Id: id, Title: "T", MediaType: mt}}
}
func deletedFav(id int64, mt string) *favoritev1.FavoriteItem {
	return &favoritev1.FavoriteItem{MediaId: id, MediaType: mt}
}
func unfetchedFav(id int64, mt string) *favoritev1.FavoriteItem {
	return &favoritev1.FavoriteItem{MediaId: id, MediaType: mt, MediaInfoFailed: true}
}
func deletedHist(id int64, mt string) *historyv1.HistoryItem {
	h := hist(id, mt, 10, false)
	h.MediaInfo = nil
	return h
}
func unfetchedHist(id int64, mt string) *historyv1.HistoryItem {
	h := deletedHist(id, mt)
	h.MediaInfoFailed = true
	return h
}

func missingItems(mt api.MediaType, n int) api.MissingPart {
	domain := shared.DomainOf(mt)
	return api.MissingPart{Kind: api.MissingKindItems, MediaType: &mt, Domain: &domain, Count: &n}
}

func bodyOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func Test收藏_没取到与已删分开说(t *testing.T) {
	for _, c := range []struct {
		name    string
		items   []*favoritev1.FavoriteItem
		cards   []int64
		missing []api.MissingPart
		failed  bool
	}{
		{"都取到", []*favoritev1.FavoriteItem{fetchedFav(1, "anime"), fetchedFav(2, "drama")}, []int64{1, 2}, nil, false},
		{"有一部已删", []*favoritev1.FavoriteItem{fetchedFav(1, "anime"), deletedFav(3, "anime")}, []int64{1}, nil, false},
		{"有几部没取到", []*favoritev1.FavoriteItem{unfetchedFav(7, "ura_anime"), fetchedFav(1, "anime"), unfetchedFav(2, "drama"), unfetchedFav(4, "drama")},
			[]int64{1}, []api.MissingPart{missingItems(api.MediaTypeDrama, 2), missingItems(api.MediaTypeUraanime, 1)}, false},
		{"整页都没取到", []*favoritev1.FavoriteItem{unfetchedFav(1, "anime"), unfetchedFav(2, "drama")}, nil, nil, true},
		{"一部已删, 其余没取到", []*favoritev1.FavoriteItem{deletedFav(3, "anime"), unfetchedFav(2, "drama")}, nil, nil, true},
		{"整页都已删", []*favoritev1.FavoriteItem{deletedFav(3, "anime")}, nil, nil, false},
		{"一部都没有", nil, nil, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, err := NewHandler(&fakeHistory{}, &fakeFavorite{items: c.items}, nil).ListFavorites(context.Background(), api.ListFavoritesRequestObject{})
			if c.failed {
				if connect.CodeOf(err) != connect.CodeUnavailable {
					t.Fatalf("应返回 unavailable, 实际 %+v err=%v", r, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			page := r.(api.ListFavorites200JSONResponse)
			var ids []int64
			for _, card := range page.Items {
				ids = append(ids, card.MediaId)
			}
			if !reflect.DeepEqual(ids, c.cards) {
				t.Errorf("卡片应为 %v, 实际 %v", c.cards, ids)
			}
			if *page.Total != len(c.items) {
				t.Errorf("total 应仍是真实总数 %d, 实际 %d", len(c.items), *page.Total)
			}
			checkMissing(t, page.Missing, c.missing, bodyOf(t, page))
		})
	}
}

func checkMissing(t *testing.T, got *[]api.MissingPart, want []api.MissingPart, body string) {
	t.Helper()
	if want == nil {
		if got != nil || strings.Contains(body, "missing") {
			t.Errorf("都取到时不应出现 missing: %s", body)
		}
		return
	}
	if got == nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("missing 应为 %s, 实际 %s", bodyOf(t, want), bodyOf(t, got))
	}
}

// 观看历史与「接着看」同一个规则; 没取到作品信息的条目照旧留在 items 里 (没有 card)。
func Test历史与接着看_没取到与已删分开说(t *testing.T) {
	lists := map[string]func(*Handler) (api.PlayStatePage, error){
		"历史": func(h *Handler) (api.PlayStatePage, error) {
			r, err := h.ListHistory(context.Background(), api.ListHistoryRequestObject{})
			if err != nil {
				return api.PlayStatePage{}, err
			}
			return api.PlayStatePage(r.(api.ListHistory200JSONResponse)), nil
		},
		"接着看": func(h *Handler) (api.PlayStatePage, error) {
			r, err := h.ListContinueWatching(context.Background(), api.ListContinueWatchingRequestObject{})
			if err != nil {
				return api.PlayStatePage{}, err
			}
			return api.PlayStatePage(r.(api.ListContinueWatching200JSONResponse)), nil
		},
	}
	ok := hist(1, "anime", 10, false)
	for name, list := range lists {
		for _, c := range []struct {
			name    string
			items   []*historyv1.HistoryItem
			missing []api.MissingPart
			failed  bool
		}{
			{"都取到", []*historyv1.HistoryItem{ok}, nil, false},
			{"有一部已删", []*historyv1.HistoryItem{ok, deletedHist(3, "anime")}, nil, false},
			{"有一部没取到", []*historyv1.HistoryItem{ok, unfetchedHist(2, "movie")}, []api.MissingPart{missingItems(api.MediaTypeMovie, 1)}, false},
			{"整页都没取到", []*historyv1.HistoryItem{unfetchedHist(1, "anime"), deletedHist(3, "anime")}, nil, true},
			{"整页都已删", []*historyv1.HistoryItem{deletedHist(3, "anime")}, nil, false},
		} {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				page, err := list(NewHandler(&fakeHistory{items: c.items}, &fakeFavorite{}, nil))
				if c.failed {
					if connect.CodeOf(err) != connect.CodeUnavailable {
						t.Fatalf("应返回 unavailable, 实际 %+v err=%v", page, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if len(page.Items) != len(c.items) {
					t.Errorf("条目应都在 (%d 条), 实际 %d", len(c.items), len(page.Items))
				}
				checkMissing(t, page.Missing, c.missing, bodyOf(t, page))
			})
		}
	}
}
