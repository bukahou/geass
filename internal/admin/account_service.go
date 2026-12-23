package admin

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"

	"github.com/bukahou/geass/pkg/binuuid"
)

const (
	recentViewerDays     = 30  // 「近几天有几个人看过东西」
	accountWatchLimit    = 6   // 侧板上最近观看列几条
	accountWatchingLimit = 100 // 一次最多问几个账号的观看
)

// AccountsWatching 一批账号的观看合计, 与近期一共有几个人看过。
type AccountsWatching struct {
	Accounts      []AccountWatching
	RecentViewers int64
}

// AccountsWatching 给账号列表用。口径与作品列表相同: watch_log 的秒数, 不限天数。
func (s *ReportService) AccountsWatching(ctx context.Context, ids []binuuid.ID) (AccountsWatching, error) {
	if len(ids) > accountWatchingLimit {
		return AccountsWatching{}, invalidQueryError(fmt.Sprintf("一次最多问 %d 个账号", accountWatchingLimit))
	}
	var out AccountsWatching
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		out.Accounts, err = s.repo.ListAccountWatching(gctx, ids)
		return err
	})
	g.Go(func() (err error) {
		out.RecentViewers, err = s.repo.CountViewers(gctx, lastDays(s.now(), recentViewerDays))
		return err
	})
	return out, g.Wait()
}

// AccountActivity 一个账号的侧板上与片库有关的部分。
type AccountActivity struct {
	AccountWatching
	accountCounts
	RecentWatches []WatchedWork
}

func (s *ReportService) AccountActivity(ctx context.Context, id binuuid.ID) (AccountActivity, error) {
	out := AccountActivity{AccountWatching: AccountWatching{UserID: id}}
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		rows, err := s.repo.ListAccountWatching(gctx, []binuuid.ID{id})
		if len(rows) > 0 {
			out.AccountWatching = rows[0]
		}
		return err
	})
	g.Go(func() (err error) {
		out.accountCounts, err = s.repo.countAccountWorks(gctx, id)
		return err
	})
	g.Go(func() (err error) {
		out.RecentWatches, err = s.recentWatches(gctx, s.now(), id, accountWatchLimit)
		return err
	})
	return out, g.Wait()
}
