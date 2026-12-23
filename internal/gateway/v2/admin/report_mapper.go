package admin

import (
	"fmt"
	"slices"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 下游 → 契约: 类型名翻成契约枚举, 按 shared.IsAdultType 分公开 / 私密 (下游不知道哪一类是私密)。

// typeOrder 片库表的行序, 与主站导航一致。⛔ 不表达哪一类是私密 —— 那只看 shared.IsAdultType。
// 不在表里的类型排在最后。
//
//mediatype:except song -- 歌曲是专辑里的一首, 后台不单独列
var typeOrder = []api.MediaType{
	api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeDrama, api.MediaTypeAlbum,
	api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice,
}

func typeRank(t api.MediaType) int {
	if i := slices.Index(typeOrder, t); i >= 0 {
		return i
	}
	return len(typeOrder)
}

var gapFields = map[adminv1.MetadataField]api.AdminMetadataField{
	adminv1.MetadataField_METADATA_FIELD_TAGS:         api.AdminMetadataFieldTags,
	adminv1.MetadataField_METADATA_FIELD_DESCRIPTION:  api.AdminMetadataFieldDescription,
	adminv1.MetadataField_METADATA_FIELD_RELEASE_DATE: api.AdminMetadataFieldReleaseDate,
	adminv1.MetadataField_METADATA_FIELD_COVER:        api.AdminMetadataFieldCover,
}

func toOverview(m *adminv1.GetOverviewResponse) (api.AdminOverview, error) {
	days, err := toWatchDays(m.GetDays())
	if err != nil {
		return api.AdminOverview{}, err
	}
	out := api.AdminOverview{
		GeneratedAt: m.GetGeneratedAt().AsTime(),
		Watch: api.AdminWatchSummary{
			TodaySeconds: m.GetTodaySeconds(), Last7DaysSeconds: m.GetLast_7DaysSeconds(),
			Previous7DaysSeconds: m.GetPrevious_7DaysSeconds(), Last30DaysSeconds: m.GetLast_30DaysSeconds(),
			WatchedDays: m.GetWatchedDays(), Days: days,
		},
		Library:         api.AdminLibrarySummary{Total: m.GetLibraryTotal(), AddedThisMonth: m.GetAddedThisMonth()},
		Quality:         api.AdminQualityTodo{Short: toWorkTally(m.GetShortWorks()), Low: toWorkTally(m.GetLowQualityWorks())},
		Gaps:            make([]api.AdminMetadataGap, 0, len(m.GetGaps())),
		FailedLogins:    api.AdminFailedLogins{WindowDays: m.GetFailedLoginWindowDays(), Count: m.GetFailedLogins()},
		RecentWatches:   toWatchedWorks(m.GetRecentWatches()),
		RecentAdditions: make([]api.AdminAddedWork, 0, len(m.GetRecentAdditions())),
		LibraryTypes:    toLibraryTypes(m.GetLibraryWindowDays(), m.GetLibrary()),
	}
	for _, g := range m.GetGaps() {
		field, ok := gapFields[g.GetField()]
		if !ok {
			return api.AdminOverview{}, fmt.Errorf("不认识的资料字段: %v", g.GetField())
		}
		gap := api.AdminMetadataGap{Field: field, Total: g.GetTotal(), ByType: make([]api.AdminTypeCount, 0, len(g.GetByType()))}
		for _, c := range g.GetByType() {
			if mt := shared.ContractMediaType(c.GetMediaType()); mt != "" {
				gap.ByType = append(gap.ByType, api.AdminTypeCount{MediaType: mt, Count: c.GetCount()})
			}
		}
		out.Gaps = append(out.Gaps, gap)
	}
	for _, w := range m.GetRecentAdditions() {
		mt := shared.ContractMediaType(w.GetMediaType())
		// 这一段没有私密标记, 客户端不会遮它: 下游多给了私密作品也不能放出去
		if mt == "" || shared.IsAdultType(mt) {
			continue
		}
		out.RecentAdditions = append(out.RecentAdditions, api.AdminAddedWork{
			MediaType: mt, MediaId: w.GetMediaId(), Title: w.GetTitle(), CoverUrl: w.GetCoverUrl(), AddedAt: w.GetAddedAt().AsTime(),
		})
	}
	return out, nil
}

func toWatchReport(m *adminv1.GetWatchReportResponse) (api.AdminWatchReport, error) {
	trend, err := toWatchDays(m.GetTrend())
	if err != nil {
		return api.AdminWatchReport{}, err
	}
	out := api.AdminWatchReport{
		GeneratedAt: m.GetGeneratedAt().AsTime(), Days: m.GetDays(), DayOptions: append([]int32{}, m.GetDayOptions()...),
		TotalSeconds: m.GetTotalSeconds(), Trend: trend,
		RecentWatches: toWatchedWorks(m.GetRecentWatches()),
		LibraryTypes:  toLibraryTypes(m.GetLibraryWindowDays(), m.GetLibrary()),
	}
	out.Hours.WindowDays = m.GetHoursWindowDays()
	out.Hours.Items = make([]api.AdminWatchHour, 0, len(m.GetHours()))
	for _, h := range m.GetHours() {
		out.Hours.Items = append(out.Hours.Items, api.AdminWatchHour{Hour: h.GetHour(), Seconds: h.GetSeconds()})
	}
	out.Completion.ByType = make([]api.AdminTypeCompletion, 0, len(m.GetCompletion()))
	for _, c := range m.GetCompletion() {
		mt := shared.ContractMediaType(c.GetMediaType())
		if mt == "" {
			continue
		}
		one := api.AdminCompletion{
			Records:   c.GetCompleted() + c.GetAboveHalf() + c.GetBelowHalf(),
			Completed: c.GetCompleted(), AboveHalf: c.GetAboveHalf(), BelowHalf: c.GetBelowHalf(),
		}
		out.Completion.ByType = append(out.Completion.ByType, api.AdminTypeCompletion{MediaType: mt, Completion: one})
		sum := &out.Completion.Total
		sum.Records += one.Records
		sum.Completed += one.Completed
		sum.AboveHalf += one.AboveHalf
		sum.BelowHalf += one.BelowHalf
	}
	return out, nil
}

// toWatchDays 把每天按类型的时长合成公开 / 私密两份。认不出的类型算进私密: 宁可多遮, 且合计不少。
func toWatchDays(days []*adminv1.WatchDay) ([]api.AdminWatchDay, error) {
	out := make([]api.AdminWatchDay, 0, len(days))
	for _, d := range days {
		date, err := time.Parse(openapi_types.DateFormat, d.GetDate())
		if err != nil {
			return nil, fmt.Errorf("下游给的日期解析失败: %w", err)
		}
		day := api.AdminWatchDay{Date: openapi_types.Date{Time: date}}
		for _, s := range d.GetByType() {
			if mt := shared.ContractMediaType(s.GetMediaType()); mt != "" && !shared.IsAdultType(mt) {
				day.PublicSeconds += s.GetSeconds()
			} else {
				day.PrivateSeconds += s.GetSeconds()
			}
		}
		out = append(out, day)
	}
	return out, nil
}

func toWatchedWorks(works []*adminv1.WatchedWork) []api.AdminWatchedWork {
	out := make([]api.AdminWatchedWork, 0, len(works))
	for _, w := range works {
		mt := shared.ContractMediaType(w.GetMediaType())
		if mt == "" {
			continue
		}
		out = append(out, api.AdminWatchedWork{
			MediaType: mt, MediaId: w.GetMediaId(), Private: shared.IsAdultType(mt), Title: w.Title, CoverUrl: w.GetCoverUrl(),
			UserId: optUUID(w.GetUserId()), UserName: w.GetUserName(), Seconds: w.GetSeconds(), WatchedAt: w.GetLastStartedAt().AsTime(),
		})
	}
	return out
}

func toLibraryTypes(windowDays int32, library []*adminv1.LibraryType) api.AdminLibraryTypes {
	out := api.AdminLibraryTypes{WindowDays: windowDays, Items: make([]api.AdminLibraryType, 0, len(library))}
	for _, l := range library {
		mt := shared.ContractMediaType(l.GetMediaType())
		if mt == "" {
			continue
		}
		row := api.AdminLibraryType{
			MediaType: mt, Private: shared.IsAdultType(mt), Total: l.GetTotal(), Favorites: l.GetFavorites(),
			WatchedSeconds: l.GetWatchedSeconds(), LatestAddedAt: timePtr(l.GetLatestAddedAt()),
		}
		if l.Watched != nil {
			row.Watched = &api.AdminWatchedShare{Count: l.GetWatched()}
			if l.GetTotal() > 0 {
				row.Watched.Ratio = float64(l.GetWatched()) / float64(l.GetTotal())
			}
		}
		out.Items = append(out.Items, row)
	}
	slices.SortStableFunc(out.Items, func(a, b api.AdminLibraryType) int { return typeRank(a.MediaType) - typeRank(b.MediaType) })
	return out
}
