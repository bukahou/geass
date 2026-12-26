package browse

import (
	"context"
	"sync"
	"time"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// typeRules 哪些类型能收藏 / 能追 / 记历史 —— 规则在 favorite / library / history 各自的服务里, 这里只是把它们的回答拿来。
// ⛔ 网关不另抄类型清单。nil = 这一条没问出来 (各段上省略, 不当成「都不能」)。
type typeRules struct {
	favoritable, followable, recorded map[api.MediaType]bool
}

// typeRulesTimeout 三条规则都是下游直接从内存里答的, 不该让目录等久; 超过就当没问出来。
const typeRulesTimeout = time.Second

// fetchTypeRules 并发问三个服务。与人无关, 访客也问。
func (h *Handler) fetchTypeRules(ctx context.Context) typeRules {
	ctx, cancel := context.WithTimeout(ctx, typeRulesTimeout)
	defer cancel()
	var (
		out typeRules
		wg  sync.WaitGroup
	)
	ask := func(where string, into *map[api.MediaType]bool, call func() ([]string, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			types, err := call()
			if err != nil {
				shared.LogDegraded(ctx, where, err)
				return
			}
			set := make(map[api.MediaType]bool, len(types))
			for _, t := range types {
				set[shared.ContractMediaType(t)] = true
			}
			*into = set
		}()
	}
	if h.favorite != nil {
		ask("browse.library.favoritable", &out.favoritable, func() ([]string, error) {
			r, err := h.favorite.ListFavoritableTypes(ctx, client.NewMediaRequest(ctx, &favoritev1.ListFavoritableTypesRequest{}))
			if err != nil {
				return nil, err
			}
			return r.Msg.GetMediaTypes(), nil
		})
	}
	if h.lib != nil {
		ask("browse.library.followable", &out.followable, func() ([]string, error) {
			r, err := h.lib.ListFollowableTypes(ctx, client.NewMediaRequest(ctx, &libraryv1.ListFollowableTypesRequest{}))
			if err != nil {
				return nil, err
			}
			return r.Msg.GetMediaTypes(), nil
		})
	}
	if h.history != nil {
		ask("browse.library.recorded", &out.recorded, func() ([]string, error) {
			r, err := h.history.ListRecordedTypes(ctx, client.NewMediaRequest(ctx, &historyv1.ListRecordedTypesRequest{}))
			if err != nil {
				return nil, err
			}
			return r.Msg.GetMediaTypes(), nil
		})
	}
	wg.Wait()
	return out
}

// applyTo 把这一类能做什么、属于公开还是私密填进它的 section。
func (r typeRules) applyTo(sec *api.LibrarySection) {
	domain := shared.DomainOf(sec.MediaType)
	sec.Domain = &domain
	sec.CanFavorite = allowed(r.favoritable, sec.MediaType)
	sec.CanFollow = allowed(r.followable, sec.MediaType)
	sec.RecordsHistory = allowed(r.recorded, sec.MediaType)
}

func allowed(types map[api.MediaType]bool, mt api.MediaType) *bool {
	if types == nil {
		return nil
	}
	v := types[mt]
	return &v
}

// updateTotals 我在追的作品里有新集的部数, 公开与私密各算各的 (private 只给看得到私密的人)。
//
// updates 为 nil (访客 / 没问出来) 时都不给; 某一边有没取到的类时那一边不给 —— ⛔ 不给一个偏小的数。
func updateTotals(canAdult bool, updates map[api.MediaType]int, unknown map[api.MediaType]bool) (public, private *int) {
	if updates == nil {
		return nil, nil
	}
	sums, short := map[api.ContentDomain]int{}, map[api.ContentDomain]bool{}
	for mt, n := range updates {
		sums[shared.DomainOf(mt)] += n
	}
	for mt := range unknown {
		short[shared.DomainOf(mt)] = true
	}
	totalOf := func(d api.ContentDomain) *int {
		if short[d] {
			return nil
		}
		n := sums[d]
		return &n
	}
	public = totalOf(api.ContentDomainPublic)
	if canAdult {
		private = totalOf(api.ContentDomainPrivate)
	}
	return public, private
}
