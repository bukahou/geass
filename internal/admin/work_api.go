package admin

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// GetConsoleShell 后台外壳要的数。
func (a *API) GetConsoleShell(ctx context.Context, req *connect.Request[adminv1.GetConsoleShellRequest]) (*connect.Response[adminv1.GetConsoleShellResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	var (
		total, accounts int64
		todo            QualityTodo
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		total, err = a.works.WorksTotal(gctx)
		return err
	})
	g.Go(func() (err error) {
		accounts, err = a.svc.repo.CountAccounts(gctx)
		return err
	})
	g.Go(func() (err error) {
		todo, err = a.quality.Todo(gctx)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, workError(ctx, err)
	}
	return connect.NewResponse(&adminv1.GetConsoleShellResponse{
		WorksTotal: total, KeywordMaxLength: keywordMaxLength, QualityPending: todo.Low.Total, AccountsTotal: accounts,
	}), nil
}

var workSortsByEnum = map[adminv1.WorkSort]WorkSort{
	adminv1.WorkSort_WORK_SORT_UNSPECIFIED:     sortAddedAt,
	adminv1.WorkSort_WORK_SORT_ADDED_AT:        sortAddedAt,
	adminv1.WorkSort_WORK_SORT_VIEWERS:         sortViewers,
	adminv1.WorkSort_WORK_SORT_FAVORITES:       sortFavorites,
	adminv1.WorkSort_WORK_SORT_WATCHED_SECONDS: sortWatchedSeconds,
	adminv1.WorkSort_WORK_SORT_LAST_WATCHED_AT: sortLastWatchedAt,
}

// metadataFieldByEnum metadataFieldEnums 的逆表。
var metadataFieldByEnum = func() map[adminv1.MetadataField]metadataField {
	m := make(map[adminv1.MetadataField]metadataField, len(metadataFieldEnums))
	for field, enum := range metadataFieldEnums {
		m[enum] = field
	}
	return m
}()

// workQueryOf 认不出的取值报 invalidQueryError, 不当成没给。
func workQueryOf(in *adminv1.ListWorksRequest) (WorkQuery, error) {
	q := WorkQuery{
		ScopeTypes: in.GetScopeTypes(), MediaType: in.GetMediaType(), Page: in.GetPage(),
		Filter: WorkFilter{MissingAny: in.GetMissingAny(), TagID: in.GetTagId(), Keyword: in.GetKeyword()},
	}
	if in != nil {
		q.Filter.Watched = in.Watched
	}
	var ok bool
	if q.Sort, ok = workSortsByEnum[in.GetSort()]; !ok {
		return q, invalidQueryError("不认识的排序")
	}
	if in.GetMissing() != adminv1.MetadataField_METADATA_FIELD_UNSPECIFIED {
		if q.Filter.Missing, ok = metadataFieldByEnum[in.GetMissing()]; !ok {
			return q, invalidQueryError("不认识的资料项")
		}
	}
	return q, nil
}

// ListWorks 作品页。
func (a *API) ListWorks(ctx context.Context, req *connect.Request[adminv1.ListWorksRequest]) (*connect.Response[adminv1.ListWorksResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	q, err := workQueryOf(req.Msg)
	if err != nil {
		return nil, workError(ctx, err)
	}
	page, err := a.works.ListWorks(ctx, q)
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.ListWorksResponse{
		GeneratedAt: timestamppb.New(page.GeneratedAt), Total: page.Total, PageSize: workPageSize, PageCount: page.PageCount,
		UnrecordedTypes: page.Unrecorded, EditLimit: workEditLimit,
	}
	for _, w := range page.Works {
		resp.Works = append(resp.Works, workToProto(w))
	}
	for _, c := range page.TypeCounts {
		resp.TypeCounts = append(resp.TypeCounts, &adminv1.TypeCount{MediaType: c.MediaType, Count: c.Count})
	}
	if page.Tag != nil {
		resp.Tag = &adminv1.Tag{Id: page.Tag.ID, Name: page.Tag.Name}
	}
	return connect.NewResponse(resp), nil
}

// GetWork 作品详情侧板。
func (a *API) GetWork(ctx context.Context, req *connect.Request[adminv1.GetWorkRequest]) (*connect.Response[adminv1.GetWorkResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	d, err := a.works.GetWork(ctx, req.Msg.GetMediaType(), req.Msg.GetMediaId())
	if err != nil {
		return nil, workError(ctx, err)
	}
	quality, err := a.quality.WorkQuality(ctx, workRef{MediaType: d.Work.MediaType, ID: d.Work.ID})
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.GetWorkResponse{
		GeneratedAt: timestamppb.New(d.GeneratedAt), Work: workToProto(d.Work), Description: d.Description,
		Taggable: d.Taggable, LastProgressPercent: d.LastProgress,
	}
	if quality != nil {
		resp.Quality = qualityToProto(*quality, defaultBitrateLineK)
	}
	for _, t := range d.Tags {
		resp.Tags = append(resp.Tags, &adminv1.Tag{Id: t.ID, Name: t.Name})
	}
	for _, f := range d.Facts {
		resp.Facts = append(resp.Facts, &adminv1.WorkFact{Label: f.Label, Value: f.Value})
	}
	for _, w := range d.Watches {
		resp.RecentWatches = append(resp.RecentWatches, &adminv1.WorkWatch{
			UserId: optID(w.UserID), UserName: w.UserName, Seconds: w.Seconds, Sessions: w.Sessions, LastStartedAt: timestamppb.New(w.LastStartedAt),
		})
	}
	return connect.NewResponse(resp), nil
}

// GetTagLibrary 标签页。
func (a *API) GetTagLibrary(ctx context.Context, req *connect.Request[adminv1.GetTagLibraryRequest]) (*connect.Response[adminv1.GetTagLibraryResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	lib, err := a.works.TagLibrary(ctx, req.Msg.GetMediaType())
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.GetTagLibraryResponse{TaggableTypes: lib.TaggableTypes, InUse: lib.InUse, Unwatched: lib.Unwatched}
	for _, t := range lib.Tags {
		resp.Tags = append(resp.Tags, &adminv1.TagUsage{
			Id: t.ID, Name: t.Name, Works: t.Works, WatchedWorks: t.WatchedWorks, WatchRecords: t.WatchRecords,
		})
	}
	return connect.NewResponse(resp), nil
}

// workError 条件不成立 → InvalidArgument, 作品不在片库 → NotFound, 库不让写 → FailedPrecondition, 改资料特有的见 editError, 其余都是内部错误。
func workError(ctx context.Context, err error) error {
	if out := editError(err); out != nil {
		return out
	}
	var invalid invalidQueryError
	switch {
	case errors.As(err, &invalid):
		return connect.NewError(connect.CodeInvalidArgument, invalid)
	case errors.Is(err, ErrWorkNotFound):
		return connect.NewError(connect.CodeNotFound, ErrWorkNotFound)
	case errors.Is(err, ErrWriteDenied):
		return connect.NewError(connect.CodeFailedPrecondition, ErrWriteDenied)
	default:
		return rpcerror.Internal(ctx, err)
	}
}

func workToProto(w Work) *adminv1.Work {
	out := &adminv1.Work{
		MediaType: w.MediaType, MediaId: w.ID, Title: w.Title, Subtitle: w.Subtitle, CoverUrl: w.CoverURL,
		Viewers: w.ViewerCount, Favorites: w.Favorites, WatchedSeconds: w.WatchedSeconds,
		LastWatchedAt: optTimestamp(w.LastWatchedAt), AddedAt: optTimestamp(w.AddedAt),
	}
	for _, f := range w.Missing {
		out.Missing = append(out.Missing, metadataFieldEnums[f])
	}
	return out
}
