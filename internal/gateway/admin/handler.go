// handler.go: admin 人员管理 BFF 的 api 层 (列表 / 改权限 / 改状态)。
package admin

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Handler struct {
	svc    *Service
	logger *slog.Logger
}

func NewHandler(user *client.UserClients, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: NewService(user, logger), logger: logger}
}

func (h *Handler) ListUsers(ctx context.Context, request api.ListUsersRequestObject) (api.ListUsersResponseObject, error) {
	statusFilter := ""
	if request.Params.Status != nil {
		statusFilter = *request.Params.Status
	}
	page, pageSize := resolvePage(request.Params.Page, request.Params.PageSize)

	pageData, err := h.svc.ListUsers(ctx, page, pageSize, statusFilter)
	if err != nil {
		return nil, err
	}
	return api.ListUsers200JSONResponse(toAdminUserPageDTO(pageData)), nil
}

// QueryUsers POST /api/admin/users — 用户列表 (POST body 版)。
func (h *Handler) QueryUsers(ctx context.Context, request api.QueryUsersRequestObject) (api.QueryUsersResponseObject, error) {
	statusFilter := ""
	var pPtr, psPtr *int32
	if request.Body != nil {
		if request.Body.Status != nil {
			statusFilter = *request.Body.Status
		}
		pPtr, psPtr = request.Body.Page, request.Body.PageSize
	}
	page, pageSize := resolvePage(pPtr, psPtr)
	pageData, err := h.svc.ListUsers(ctx, page, pageSize, statusFilter)
	if err != nil {
		return nil, err
	}
	return api.QueryUsers200JSONResponse(toAdminUserPageDTO(pageData)), nil
}

func (h *Handler) UpdateUserRole(ctx context.Context, request api.UpdateUserRoleRequestObject) (api.UpdateUserRoleResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.UpdateRole(ctx, request.Id, request.Body.Role); err != nil {
		return nil, err
	}
	return api.UpdateUserRole204Response{}, nil
}

func (h *Handler) UpdateUserStatus(ctx context.Context, request api.UpdateUserStatusRequestObject) (api.UpdateUserStatusResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.SetStatus(ctx, request.Id, request.Body.Status); err != nil {
		return nil, err
	}
	return api.UpdateUserStatus204Response{}, nil
}

// resolvePage 解析分页参数 (缺省 page=1 / pageSize=20)。
func resolvePage(page, pageSize *int32) (int32, int32) {
	p := int32(1)
	if page != nil && *page > 0 {
		p = *page
	}
	ps := int32(20)
	if pageSize != nil && *pageSize > 0 {
		ps = *pageSize
	}
	return p, ps
}
