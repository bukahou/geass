package admin

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// GetOverview 总览页。
func (a *API) GetOverview(ctx context.Context, req *connect.Request[adminv1.GetOverviewRequest]) (*connect.Response[adminv1.GetOverviewResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	o, err := a.reports.Overview(ctx, req.Msg.GetRecentAdditionTypes())
	if err != nil {
		return nil, reportError(ctx, err)
	}
	resp := &adminv1.GetOverviewResponse{
		GeneratedAt:  timestamppb.New(o.GeneratedAt),
		TodaySeconds: o.TodaySeconds, Last_7DaysSeconds: o.Last7DaysSeconds,
		Previous_7DaysSeconds: o.Previous7DaysSeconds, Last_30DaysSeconds: o.Last30DaysSeconds,
		WatchedDays: o.WatchedDays, Days: watchDaysToProto(o.Days),
		LibraryTotal: o.LibraryTotal, AddedThisMonth: o.AddedThisMonth,
		FailedLoginWindowDays: overviewDays, FailedLogins: o.FailedLogins,
		RecentWatches:     watchedWorksToProto(o.RecentWatches),
		LibraryWindowDays: libraryWindowDays, Library: libraryToProto(o.Library),
		ShortWorks: tallyToProto(o.Quality.Short), LowQualityWorks: tallyToProto(o.Quality.Low),
	}
	for _, g := range o.Gaps {
		gap := &adminv1.MetadataGap{Field: metadataFieldEnums[g.Field], Total: g.Total}
		for _, c := range g.ByType {
			gap.ByType = append(gap.ByType, &adminv1.TypeCount{MediaType: c.MediaType, Count: c.Count})
		}
		resp.Gaps = append(resp.Gaps, gap)
	}
	for _, w := range o.RecentAdditions {
		resp.RecentAdditions = append(resp.RecentAdditions, &adminv1.AddedWork{
			MediaType: w.MediaType, MediaId: w.ID, Title: w.Title, CoverUrl: w.CoverURL, AddedAt: timestamppb.New(w.CreatedAt),
		})
	}
	return connect.NewResponse(resp), nil
}

// GetWatchReport 观看页。
func (a *API) GetWatchReport(ctx context.Context, req *connect.Request[adminv1.GetWatchReportRequest]) (*connect.Response[adminv1.GetWatchReportResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	r, err := a.reports.WatchReport(ctx, req.Msg.GetDays())
	if err != nil {
		return nil, reportError(ctx, err)
	}
	resp := &adminv1.GetWatchReportResponse{
		GeneratedAt: timestamppb.New(r.GeneratedAt),
		Days:        r.Days, DayOptions: reportDayOptions, TotalSeconds: r.TotalSeconds,
		Trend: watchDaysToProto(r.Trend), HoursWindowDays: hourWindowDays,
		RecentWatches:     watchedWorksToProto(r.RecentWatches),
		LibraryWindowDays: libraryWindowDays, Library: libraryToProto(r.Library),
	}
	for _, h := range r.Hours {
		resp.Hours = append(resp.Hours, &adminv1.WatchHour{Hour: h.Hour, Seconds: h.Seconds})
	}
	for _, c := range r.Completion {
		resp.Completion = append(resp.Completion, &adminv1.CompletionByType{
			MediaType: c.MediaType, Completed: c.Completed, AboveHalf: c.AboveHalf, BelowHalf: c.BelowHalf,
		})
	}
	return connect.NewResponse(resp), nil
}

// reportError 请求写错的两种情况回 InvalidArgument, 其余都是内部错误。
func reportError(ctx context.Context, err error) error {
	if errors.Is(err, ErrUnsupportedDays) || errors.Is(err, ErrNoRecentTypes) {
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	return rpcerror.Internal(ctx, err)
}

var metadataFieldEnums = map[metadataField]adminv1.MetadataField{
	fieldTags:        adminv1.MetadataField_METADATA_FIELD_TAGS,
	fieldDescription: adminv1.MetadataField_METADATA_FIELD_DESCRIPTION,
	fieldReleaseDate: adminv1.MetadataField_METADATA_FIELD_RELEASE_DATE,
	fieldCover:       adminv1.MetadataField_METADATA_FIELD_COVER,
}

func watchDaysToProto(days []WatchDay) []*adminv1.WatchDay {
	out := make([]*adminv1.WatchDay, 0, len(days))
	for _, d := range days {
		day := &adminv1.WatchDay{Date: d.Date}
		for t, sec := range d.ByType {
			day.ByType = append(day.ByType, &adminv1.TypeSeconds{MediaType: t, Seconds: sec})
		}
		slices.SortFunc(day.ByType, func(a, b *adminv1.TypeSeconds) int { return strings.Compare(a.MediaType, b.MediaType) })
		out = append(out, day)
	}
	return out
}

func watchedWorksToProto(works []WatchedWork) []*adminv1.WatchedWork {
	out := make([]*adminv1.WatchedWork, 0, len(works))
	for _, w := range works {
		out = append(out, &adminv1.WatchedWork{
			MediaType: w.MediaType, MediaId: w.MediaID, Title: w.Title, CoverUrl: w.CoverURL,
			UserId: optID(w.UserID), UserName: w.UserName, Seconds: w.Seconds, LastStartedAt: timestamppb.New(w.LastStartedAt),
		})
	}
	return out
}

func libraryToProto(library []LibraryType) []*adminv1.LibraryType {
	out := make([]*adminv1.LibraryType, 0, len(library))
	for _, l := range library {
		out = append(out, &adminv1.LibraryType{
			MediaType: l.MediaType, Total: l.Total, Watched: l.Watched, Favorites: l.Favorites,
			WatchedSeconds: l.WatchedSeconds, LatestAddedAt: optTimestamp(l.LatestAddedAt),
		})
	}
	return out
}

func tallyToProto(t WorkTally) *adminv1.WorkTally {
	out := &adminv1.WorkTally{Total: t.Total}
	for _, c := range t.ByType {
		out.ByType = append(out.ByType, &adminv1.TypeCount{MediaType: c.MediaType, Count: c.Count})
	}
	return out
}

func optTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

// optID 没有 (账号已经不在了) 给空串。
func optID(id *binuuid.ID) string {
	if id == nil {
		return ""
	}
	return id.String()
}
