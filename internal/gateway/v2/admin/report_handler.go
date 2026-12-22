package admin

import (
	"context"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// GetAdminOverview GET /api/v2/admin/overview —— 后台总览页。
// 「最近入库」只列公开片库: 哪些类型公开由 shared.IsAdultType 决定, 点名传给下游。
func (h *Handler) GetAdminOverview(ctx context.Context, _ api.GetAdminOverviewRequestObject) (api.GetAdminOverviewResponseObject, error) {
	resp, err := h.report.GetOverview(ctx, client.NewMediaRequest(ctx, &adminv1.GetOverviewRequest{
		RecentAdditionTypes: shared.DownstreamTypesWhere(func(t api.MediaType) bool { return !shared.IsAdultType(t) }),
	}))
	if err != nil {
		return nil, err
	}
	out, err := toOverview(resp.Msg)
	if err != nil {
		return nil, err
	}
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
