package admin

import (
	"context"
	"unicode/utf8"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 作品与标签两页。生成的代码只把枚举参数当字符串收下, 不核对取值 —— 认不出的在这里逐个拒绝,
// ⛔ 不当成没给: 客户端会以为自己筛了, 看到的却是另一份结果。

// GetAdminShell GET /api/v2/admin/shell —— 后台外壳要的数。
func (h *Handler) GetAdminShell(ctx context.Context, _ api.GetAdminShellRequestObject) (api.GetAdminShellResponseObject, error) {
	resp, err := h.report.GetConsoleShell(ctx, client.NewMediaRequest(ctx, &adminv1.GetConsoleShellRequest{}))
	if err != nil {
		return nil, err
	}
	return api.GetAdminShell200JSONResponse{
		WorksTotal: resp.Msg.GetWorksTotal(), AccountsTotal: resp.Msg.GetAccountsTotal(), QualityPending: resp.Msg.GetQualityPending(), KeywordMaxLength: resp.Msg.GetKeywordMaxLength(),
	}, nil
}

// ListAdminWorks GET /api/v2/admin/works —— 后台作品页。
func (h *Handler) ListAdminWorks(ctx context.Context, req api.ListAdminWorksRequestObject) (api.ListAdminWorksResponseObject, error) {
	in, view, err := toListWorksRequest(req.Params)
	if err != nil {
		return nil, err
	}
	resp, err := h.report.ListWorks(ctx, client.NewMediaRequest(ctx, in))
	if err != nil {
		return nil, err
	}
	out, err := toWorkPage(resp.Msg, view)
	if err != nil {
		return nil, err
	}
	return api.ListAdminWorks200JSONResponse(out), nil
}

// GetAdminWork GET /api/v2/admin/works/{mediaType}/{mediaId} —— 后台作品详情侧板。
func (h *Handler) GetAdminWork(ctx context.Context, req api.GetAdminWorkRequestObject) (api.GetAdminWorkResponseObject, error) {
	mediaType, err := workType(req.MediaType)
	if err != nil {
		return nil, err
	}
	resp, err := h.report.GetWork(ctx, client.NewMediaRequest(ctx, &adminv1.GetWorkRequest{MediaType: mediaType, MediaId: req.MediaId}))
	if err != nil {
		return nil, err
	}
	out, err := toWorkDetail(resp.Msg)
	if err != nil {
		return nil, err
	}
	return api.GetAdminWork200JSONResponse(out), nil
}

// GetAdminTagLibrary GET /api/v2/admin/tags —— 后台标签页。
func (h *Handler) GetAdminTagLibrary(ctx context.Context, req api.GetAdminTagLibraryRequestObject) (api.GetAdminTagLibraryResponseObject, error) {
	mt := api.MediaTypeAnime
	if req.Params.Type != nil {
		mt = *req.Params.Type
	}
	mediaType, err := workType(mt)
	if err != nil {
		return nil, err
	}
	resp, err := h.report.GetTagLibrary(ctx, client.NewMediaRequest(ctx, &adminv1.GetTagLibraryRequest{MediaType: mediaType}))
	if err != nil {
		return nil, err
	}
	return api.GetAdminTagLibrary200JSONResponse(toTagLibrary(mt, resp.Msg)), nil
}

// workType 作品类型翻成下游的写法。歌曲不是单独的作品 (它是专辑里的一首), 后台不列。
func workType(mt api.MediaType) (string, error) {
	if ds := shared.DownstreamMediaType(mt); ds != "" && mt != api.MediaTypeSong {
		return ds, nil
	}
	return "", shared.BadRequest("不认识的作品类型")
}

// scopeTypes 一个范围里有哪些类型 (下游的写法)。哪一边是私密只看 shared.IsAdultType。
func scopeTypes(scope api.AdminWorkScope) []string {
	return shared.DownstreamTypesWhere(func(t api.MediaType) bool {
		if t == api.MediaTypeSong {
			return false
		}
		return scope == api.AdminWorkScopeAll || (scope == api.AdminWorkScopePrivate) == shared.IsAdultType(t)
	})
}

// workView 这一次实际用的范围、排序与页码, 写进响应: 客户端不用另猜默认值。
type workView struct {
	scope api.AdminWorkScope
	sort  api.AdminWorkSort
	page  int32
}

var workSortEnums = map[api.AdminWorkSort]adminv1.WorkSort{
	api.AdminWorkSortAddedAt:        adminv1.WorkSort_WORK_SORT_ADDED_AT,
	api.AdminWorkSortViewers:        adminv1.WorkSort_WORK_SORT_VIEWERS,
	api.AdminWorkSortFavorites:      adminv1.WorkSort_WORK_SORT_FAVORITES,
	api.AdminWorkSortWatchedSeconds: adminv1.WorkSort_WORK_SORT_WATCHED_SECONDS,
	api.AdminWorkSortLastWatchedAt:  adminv1.WorkSort_WORK_SORT_LAST_WATCHED_AT,
}

var workGapEnums = map[api.AdminWorkGap]adminv1.MetadataField{
	api.AdminWorkGapTags:        adminv1.MetadataField_METADATA_FIELD_TAGS,
	api.AdminWorkGapDescription: adminv1.MetadataField_METADATA_FIELD_DESCRIPTION,
	api.AdminWorkGapReleaseDate: adminv1.MetadataField_METADATA_FIELD_RELEASE_DATE,
	api.AdminWorkGapCover:       adminv1.MetadataField_METADATA_FIELD_COVER,
}

func toListWorksRequest(p api.ListAdminWorksParams) (*adminv1.ListWorksRequest, workView, error) {
	in := &adminv1.ListWorksRequest{Watched: p.Watched}
	view := workView{scope: api.AdminWorkScopePublic, sort: api.AdminWorkSortAddedAt, page: 1}
	fail := func(msg string) (*adminv1.ListWorksRequest, workView, error) {
		return nil, workView{}, shared.BadRequest(msg)
	}

	if p.Type != nil {
		mediaType, err := workType(*p.Type)
		if err != nil {
			return nil, workView{}, err
		}
		in.MediaType = mediaType
		if shared.IsAdultType(*p.Type) {
			view.scope = api.AdminWorkScopePrivate
		}
	}
	if p.Scope != nil {
		inferred := view.scope
		view.scope = *p.Scope
		if !view.scope.Valid() {
			return fail("不认识的范围")
		}
		if p.Type != nil && view.scope != api.AdminWorkScopeAll && view.scope != inferred {
			return fail("这个类型不在所选的范围里")
		}
	}
	in.ScopeTypes = scopeTypes(view.scope)

	if p.Missing != nil {
		field, ok := workGapEnums[*p.Missing]
		in.MissingAny, in.Missing = *p.Missing == api.AdminWorkGapAny, field
		if !ok && !in.MissingAny {
			return fail("不认识的资料项")
		}
	}
	if p.Tag != nil {
		// 0 在下游是「不按标签筛」, 明写 tag=0 不能悄悄变成不筛
		if *p.Tag < 1 {
			return fail("不认识的标签")
		}
		in.TagId = *p.Tag
	}
	if p.Q != nil {
		if !utf8.ValidString(*p.Q) {
			return fail("搜索词不是有效的文字")
		}
		in.Keyword = *p.Q
	}
	if p.Sort != nil {
		view.sort = *p.Sort
	}
	sort, ok := workSortEnums[view.sort]
	if !ok {
		return fail("不认识的排序")
	}
	in.Sort = sort
	if p.Page != nil {
		view.page = *p.Page
	}
	if view.page < 1 {
		return fail("页码从 1 开始")
	}
	in.Page = view.page
	return in, view, nil
}
