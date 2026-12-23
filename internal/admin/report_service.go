package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bukahou/geass/internal/mediaurl"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 总览 / 观看两页的口径。天数、条数这些数随响应下发, 前端不另写一份。
const (
	overviewDays        = 30 // 总览的柱图、「近 30 天」与登录失败
	hourWindowDays      = 60 // 「几点在看」累计多少天
	libraryWindowDays   = 60 // 片库表里「近 N 天观看」
	recentWatchDays     = 60 // 最近观看最多往回找多少天
	overviewWatchLimit  = 7
	reportWatchLimit    = 9
	overviewRecentLimit = 18
)

// reportDayOptions 观看页可选的天数, 从小到大; 第一个是默认。
var reportDayOptions = []int32{30, 60}

var (
	// ErrUnsupportedDays 请求的天数不在 reportDayOptions 里。
	ErrUnsupportedDays = errors.New("不支持这个天数")
	// ErrNoRecentTypes 「最近入库」一个认识的类型都没点名。
	ErrNoRecentTypes = errors.New("没有指定最近入库要列的类型")
)

// ReportService 总览与观看两页的取数与口径。
type ReportService struct {
	repo       *Repository
	quality    *QualityService
	cdnBaseURL string
	now        func() time.Time
}

// NewReportService 构造; mediaCDNBaseURL 用来把相对封面路径拼成完整地址。
func NewReportService(repo *Repository, quality *QualityService, mediaCDNBaseURL string) *ReportService {
	return &ReportService{repo: repo, quality: quality, cdnBaseURL: mediaCDNBaseURL, now: time.Now}
}

// WatchDay 一天的观看时长, 按类型分开。
type WatchDay struct {
	Date   string
	ByType map[string]int64
}

// MetadataGap 缺某项资料的作品数。
type MetadataGap struct {
	Field  metadataField
	Total  int64
	ByType []TypeCount
}

// TypeCount 某一类的数量。
type TypeCount struct {
	MediaType string
	Count     int64
}

// WatchedWork 最近观看的一条。
type WatchedWork struct {
	WatchedWorkRow
	CoverURL string
}

// AddedWork 最近入库的一部。
type AddedWork struct {
	RecentRow
	CoverURL string
}

// LibraryType 片库表的一行。
type LibraryType struct {
	LibraryTypeRow
	WatchedSeconds int64
}

// Overview 总览页。
type Overview struct {
	GeneratedAt          time.Time
	TodaySeconds         int64
	Last7DaysSeconds     int64
	Previous7DaysSeconds int64
	Last30DaysSeconds    int64
	WatchedDays          int32
	Days                 []WatchDay
	LibraryTotal         int64
	AddedThisMonth       int64
	Gaps                 []MetadataGap
	Quality              QualityTodo
	FailedLogins         int64
	RecentWatches        []WatchedWork
	RecentAdditions      []AddedWork
	Library              []LibraryType
}

// WatchReport 观看页。
type WatchReport struct {
	GeneratedAt   time.Time
	Days          int32
	TotalSeconds  int64
	Trend         []WatchDay
	Hours         []HourSeconds
	Completion    []CompletionTypeRow
	RecentWatches []WatchedWork
	Library       []LibraryType
}

// Overview 总览页要的全部数据。recentTypes = 「最近入库」要列的类型 (见 ErrNoRecentTypes)。
func (s *ReportService) Overview(ctx context.Context, recentTypes []string) (Overview, error) {
	recentTables := knownTables(recentTypes)
	if len(recentTables) == 0 {
		return Overview{}, ErrNoRecentTypes
	}
	now := s.now()
	out := Overview{GeneratedAt: now}
	var (
		watched []DayTypeSeconds
		recent  []RecentRow
		library []LibraryTypeRow
	)
	g, gctx := errgroup.WithContext(ctx)
	// 片库表要近 60 天、柱图要近 30 天: 取一次长的, 短的从里面切
	g.Go(func() (err error) {
		watched, err = s.repo.WatchSecondsByDay(gctx, lastDays(now, libraryWindowDays))
		return err
	})
	g.Go(func() (err error) {
		library, err = s.repo.LibraryTypes(gctx, startOfMonth(now))
		return err
	})
	g.Go(func() (err error) {
		out.RecentWatches, err = s.recentWatches(gctx, now, binuuid.Nil, overviewWatchLimit)
		return err
	})
	g.Go(func() (err error) {
		recent, err = s.repo.listRecentIn(gctx, recentTables, overviewRecentLimit)
		return err
	})
	g.Go(func() (err error) {
		out.FailedLogins, err = s.repo.CountFailedLogins(gctx, lastDays(now, overviewDays))
		return err
	})
	g.Go(func() (err error) {
		out.Quality, err = s.quality.Todo(gctx)
		return err
	})
	if err := g.Wait(); err != nil {
		return Overview{}, err
	}

	out.Days = fillDays(lastDays(now, overviewDays), watched)
	for i, day := range out.Days {
		sec, fromToday := day.total(), len(out.Days)-1-i
		out.Last30DaysSeconds += sec
		if sec > 0 {
			out.WatchedDays++
		}
		switch {
		case fromToday < 7:
			out.Last7DaysSeconds += sec
		case fromToday < 14:
			out.Previous7DaysSeconds += sec
		}
		if fromToday == 0 {
			out.TodaySeconds = sec
		}
	}
	for _, row := range library {
		out.LibraryTotal += row.Total
		out.AddedThisMonth += row.Added
	}
	out.Gaps = metadataGaps(library)
	out.Library = withWatchedSeconds(library, watched)
	for _, row := range recent {
		out.RecentAdditions = append(out.RecentAdditions, AddedWork{RecentRow: row, CoverURL: mediaurl.BuildCoverURL(s.cdnBaseURL, row.CoverPath)})
	}
	return out, nil
}

// WatchReport 观看页要的全部数据。days = 0 取默认; 不在 reportDayOptions 里的报 ErrUnsupportedDays。
func (s *ReportService) WatchReport(ctx context.Context, days int32) (WatchReport, error) {
	if days == 0 {
		days = reportDayOptions[0]
	}
	if !slices.Contains(reportDayOptions, days) {
		return WatchReport{}, fmt.Errorf("%w: %d", ErrUnsupportedDays, days)
	}
	now := s.now()
	out := WatchReport{GeneratedAt: now, Days: days}
	var (
		watched []DayTypeSeconds
		hours   []HourSeconds
		library []LibraryTypeRow
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		watched, err = s.repo.WatchSecondsByDay(gctx, lastDays(now, max(int(days), libraryWindowDays)))
		return err
	})
	g.Go(func() (err error) {
		hours, err = s.repo.WatchSecondsByHour(gctx, lastDays(now, hourWindowDays))
		return err
	})
	g.Go(func() (err error) {
		library, err = s.repo.LibraryTypes(gctx, startOfMonth(now))
		return err
	})
	g.Go(func() (err error) {
		out.RecentWatches, err = s.recentWatches(gctx, now, binuuid.Nil, reportWatchLimit)
		return err
	})
	g.Go(func() (err error) {
		out.Completion, err = s.repo.CompletionByType(gctx)
		return err
	})
	if err := g.Wait(); err != nil {
		return WatchReport{}, err
	}

	out.Trend = fillDays(lastDays(now, int(days)), watched)
	for _, day := range out.Trend {
		out.TotalSeconds += day.total()
	}
	out.Hours = fillHours(hours)
	out.Library = withWatchedSeconds(library, inWindow(lastDays(now, libraryWindowDays), watched))
	return out, nil
}

func (s *ReportService) recentWatches(ctx context.Context, now time.Time, user binuuid.ID, limit int) ([]WatchedWork, error) {
	rows, err := s.repo.RecentWatchedWorks(ctx, lastDays(now, recentWatchDays), user, limit)
	if err != nil {
		return nil, err
	}
	out := make([]WatchedWork, 0, len(rows))
	for _, row := range rows {
		out = append(out, WatchedWork{WatchedWorkRow: row, CoverURL: mediaurl.BuildCoverURL(s.cdnBaseURL, row.CoverPath)})
	}
	return out, nil
}
