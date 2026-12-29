package admin

import (
	"context"

	"connectrpc.com/connect"
	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"golang.org/x/sync/errgroup"
)

// GetAdminOverview GET /api/v2/admin/overview —— 后台总览页。
// 「最近入库」只列公开片库: 哪些类型公开由 shared.IsAdultType 决定, 点名传给下游。
func (h *Handler) GetAdminOverview(ctx context.Context, _ api.GetAdminOverviewRequestObject) (api.GetAdminOverviewResponseObject, error) {
	var (
		overview *connect.Response[adminv1.GetOverviewResponse]
		lockouts *connect.Response[userv1.ListLockoutsResponse]
		mail     *connect.Response[userv1.GetMailReportResponse]
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		overview, err = h.report.GetOverview(gctx, client.NewMediaRequest(gctx, &adminv1.GetOverviewRequest{
			RecentAdditionTypes: shared.DownstreamTypesWhere(func(t api.MediaType) bool { return !shared.IsAdultType(t) }),
		}))
		return err
	})
	g.Go(func() (err error) {
		lockouts, err = h.user.ListLockouts(gctx, client.NewMediaRequest(gctx, &userv1.ListLockoutsRequest{}))
		return err
	})
	g.Go(func() (err error) {
		mail, err = h.user.GetMailReport(gctx, client.NewMediaRequest(gctx, &userv1.GetMailReportRequest{}))
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	out, err := toOverview(overview.Msg)
	if err != nil {
		return nil, err
	}
	out.FailedLogins.LockedAccounts = int32(len(lockouts.Msg.GetAccounts()))
	out.FailedLogins.LockedAddresses = int32(len(lockouts.Msg.GetAddresses()))
	out.MailFailures = toMailFailures(mail.Msg)
	return api.GetAdminOverview200JSONResponse(out), nil
}

// GetAdminWatchReport GET /api/v2/admin/watch-report —— 后台观看页。天数合不合法由下游判断。
func (h *Handler) GetAdminWatchReport(ctx context.Context, req api.GetAdminWatchReportRequestObject) (api.GetAdminWatchReportResponseObject, error) {
	in := &adminv1.GetWatchReportRequest{}
	if req.Params.Days != nil {
		// 0 在下游是「用默认」; 客户端明写 days=0 是一个不支持的天数, 不能悄悄变成默认
		if *req.Params.Days == 0 {
			return nil, shared.BadRequest("不支持这个天数")
		}
		in.Days = *req.Params.Days
	}
	resp, err := h.report.GetWatchReport(ctx, client.NewMediaRequest(ctx, in))
	if err != nil {
		return nil, err
	}
	out, err := toWatchReport(resp.Msg)
	if err != nil {
		return nil, err
	}
	return api.GetAdminWatchReport200JSONResponse(out), nil
}
