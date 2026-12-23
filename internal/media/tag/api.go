package tag

import (
	"context"

	"connectrpc.com/connect"

	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	"github.com/bukahou/geass/gen/media/tag/v1/tagv1connect"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 TagService 的 gRPC handler 层 (实现 tagv1connect.TagServiceHandler)。
//
// 只有 ListByIDs 一个 RPC。
// 错误处理: 全走 internalErr (pkg/rpcerror; tag 不存在不算错误, 返回空 slice)。
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: API 必须实现完整 TagServiceHandler 契约。
var _ tagv1connect.TagServiceHandler = (*API)(nil)

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[tagv1.ListByIDsRequest]) (*connect.Response[tagv1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&tagv1.ListByIDsResponse{Items: tagsToProto(items)}), nil
}

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}
