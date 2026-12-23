package admin

import (
	"fmt"
	"slices"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

func toWorkPage(m *adminv1.ListWorksResponse, view workView) (api.AdminWorkPage, error) {
	out := api.AdminWorkPage{
		GeneratedAt: m.GetGeneratedAt().AsTime(), Scope: view.scope, Sort: view.sort,
		Total: m.GetTotal(), Page: view.page, PageSize: m.GetPageSize(), PageCount: m.GetPageCount(),
		TypeCounts:      make([]api.AdminTypeCount, 0, len(m.GetTypeCounts())),
		UnrecordedTypes: contractTypes(m.GetUnrecordedTypes()),
		EditLimit:       m.GetEditLimit(),
		Items:           make([]api.AdminWork, 0, len(m.GetWorks())),
	}
	for _, c := range m.GetTypeCounts() {
		if mt := shared.ContractMediaType(c.GetMediaType()); mt != "" {
			out.TypeCounts = append(out.TypeCounts, api.AdminTypeCount{MediaType: mt, Count: c.GetCount()})
			out.ScopeTotal += c.GetCount()
		}
	}
	slices.SortStableFunc(out.TypeCounts, func(a, b api.AdminTypeCount) int { return typeRank(a.MediaType) - typeRank(b.MediaType) })
	if t := m.GetTag(); t != nil {
		out.Tag = &api.AdminTag{Id: t.GetId(), Name: t.GetName()}
	}
	for _, w := range m.GetWorks() {
		work, err := toWork(w)
		if err != nil {
			return api.AdminWorkPage{}, err
		}
		out.Items = append(out.Items, work)
	}
	return out, nil
}

// toWork 认不出的类型或资料项都报错: 少一行、少一个「缺」都会让页面上的数对不上。
func toWork(w *adminv1.Work) (api.AdminWork, error) {
	mt := shared.ContractMediaType(w.GetMediaType())
	if mt == "" {
		return api.AdminWork{}, fmt.Errorf("不认识的作品类型: %q", w.GetMediaType())
	}
	out := api.AdminWork{
		MediaType: mt, MediaId: w.GetMediaId(), Private: shared.IsAdultType(mt), Title: w.GetTitle(), Subtitle: w.GetSubtitle(), CoverUrl: w.GetCoverUrl(),
		Missing: make([]api.AdminMetadataField, 0, len(w.GetMissing())), Viewers: w.Viewers, Favorites: w.GetFavorites(), WatchedSeconds: w.GetWatchedSeconds(),
		LastWatchedAt: timePtr(w.GetLastWatchedAt()), AddedAt: timePtr(w.GetAddedAt()),
	}
	for _, f := range w.GetMissing() {
		field, ok := gapFields[f]
		if !ok {
			return api.AdminWork{}, fmt.Errorf("不认识的资料字段: %v", f)
		}
		out.Missing = append(out.Missing, field)
	}
	return out, nil
}

func toWorkDetail(m *adminv1.GetWorkResponse) (api.AdminWorkDetail, error) {
	work, err := toWork(m.GetWork())
	if err != nil {
		return api.AdminWorkDetail{}, err
	}
	out := api.AdminWorkDetail{
		GeneratedAt: m.GetGeneratedAt().AsTime(), Work: work, Description: shared.OptStr(m.GetDescription()),
		Facts: make([]api.AdminWorkFact, 0, len(m.GetFacts())), LastProgressPercent: m.LastProgressPercent,
		RecentWatches: make([]api.AdminWorkWatch, 0, len(m.GetRecentWatches())),
	}
	if q := m.GetQuality(); q != nil {
		quality, err := toWorkQuality(q)
		if err != nil {
			return api.AdminWorkDetail{}, err
		}
		out.Quality = &quality
	}
	if m.GetTaggable() {
		tags := make([]api.AdminTag, 0, len(m.GetTags()))
		for _, t := range m.GetTags() {
			tags = append(tags, api.AdminTag{Id: t.GetId(), Name: t.GetName()})
		}
		out.Tags = &tags
	}
	for _, f := range m.GetFacts() {
		out.Facts = append(out.Facts, api.AdminWorkFact{Label: f.GetLabel(), Value: f.GetValue()})
	}
	for _, w := range m.GetRecentWatches() {
		out.RecentWatches = append(out.RecentWatches, api.AdminWorkWatch{
			UserId: optUUID(w.GetUserId()), UserName: w.GetUserName(), Seconds: w.GetSeconds(), Sessions: w.GetSessions(), WatchedAt: w.GetLastStartedAt().AsTime(),
		})
	}
	return out, nil
}

func toTagLibrary(mt api.MediaType, m *adminv1.GetTagLibraryResponse) api.AdminTagLibrary {
	out := api.AdminTagLibrary{
		Type: mt, Private: shared.IsAdultType(mt), Types: contractTypes(m.GetTaggableTypes()),
		Total: int32(len(m.GetTags())), InUse: m.GetInUse(), Unwatched: m.GetUnwatched(),
		Items: make([]api.AdminTagUsage, 0, len(m.GetTags())),
	}
	for _, t := range m.GetTags() {
		out.Items = append(out.Items, api.AdminTagUsage{
			Id: t.GetId(), Name: t.GetName(), Works: t.GetWorks(), WatchedWorks: t.GetWatchedWorks(), WatchRecords: t.GetWatchRecords(),
		})
	}
	return out
}

// contractTypes 下游类型名 → 契约枚举, 按主站导航的顺序。
func contractTypes(names []string) []api.MediaType {
	out := make([]api.MediaType, 0, len(names))
	for _, name := range names {
		if mt := shared.ContractMediaType(name); mt != "" {
			out = append(out, mt)
		}
	}
	slices.SortStableFunc(out, func(a, b api.MediaType) int { return typeRank(a) - typeRank(b) })
	return out
}
