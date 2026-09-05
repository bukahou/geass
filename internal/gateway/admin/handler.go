// handler.go: admin 人员管理 BFF 的 api 层 (列表 / 改权限 / 改状态)。
package admin

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/bukahou/geass-v3/gen/admin/v1/adminv1connect"
	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
	"github.com/bukahou/geass-v3/internal/gateway/shared"
)

type Handler struct {
	svc *Service
	// adminClient 指向 admin 服务 (分析/运维, console_handler.go 用)。
	// 人员管理三端点仍走 user 服务 (svc), 迁移另议。
	adminClient adminv1connect.AdminServiceClient
}

func NewHandler(user *client.UserClients, adminClient adminv1connect.AdminServiceClient) *Handler {
	return &Handler{svc: NewService(user), adminClient: adminClient}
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
	page, pageSize := shared.ResolvePage(pPtr, psPtr)
	pageData, err := h.svc.ListUsers(ctx, page, pageSize, statusFilter)
	if err != nil {
		return nil, err
	}
	return api.QueryUsers200JSONResponse(toAdminUserPageDTO(pageData)), nil
}

func (h *Handler) GrantUserPermission(ctx context.Context, request api.GrantUserPermissionRequestObject) (api.GrantUserPermissionResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.GrantPermission(ctx, request.Id.String(), request.Body.Permission); err != nil {
		return nil, err
	}
	return api.GrantUserPermission204Response{}, nil
}

func (h *Handler) RevokeUserPermission(ctx context.Context, request api.RevokeUserPermissionRequestObject) (api.RevokeUserPermissionResponseObject, error) {
	if err := h.svc.RevokePermission(ctx, request.Id.String(), request.Params.Permission); err != nil {
		return nil, err
	}
	return api.RevokeUserPermission204Response{}, nil
}

func (h *Handler) UpdateUserStatus(ctx context.Context, request api.UpdateUserStatusRequestObject) (api.UpdateUserStatusResponseObject, error) {
	if request.Body == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少请求体"))
	}
	if err := h.svc.SetStatus(ctx, request.Id.String(), request.Body.Status); err != nil {
		return nil, err
	}
	return api.UpdateUserStatus204Response{}, nil
}
