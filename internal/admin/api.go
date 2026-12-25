package admin

import (
	"errors"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/pkg/permission"
)

// MetadataKeyPermissions 与 gateway 注入的 header 对齐。
//
// ⚠️ 值是【逗号分隔】的权限串。gateway 在门禁时已经查过一次权限,
// 顺手注入下来, 免得每个下游各查一次。
const MetadataKeyPermissions = "X-User-Permissions"

// API 实现 AdminService 的 Connect handler。
type API struct {
	svc     *Service
	reports *ReportService
	works   *WorkService
	quality *QualityService
	edits   *WorkEditService
}

func NewAPI(svc *Service, reports *ReportService, works *WorkService, quality *QualityService, edits *WorkEditService) *API {
	return &API{svc: svc, reports: reports, works: works, quality: quality, edits: edits}
}

// requireAdmin 是纵深防御: gateway 的 RESTAdminPrefixes 已按前缀门禁,
// 但 admin 服务读的是全站数据, 多验一层的成本远低于门禁配置失误的代价。
func requireAdmin[T any](req *connect.Request[T]) error {
	raw := req.Header().Get(MetadataKeyPermissions)
	// ⚠️ 空串 = 没有任何权限 = 拒绝。⛔ 不得把"header 缺失"当成"跳过检查" ——
	// 那会让一个忘了注入的 gateway 配置变成全站越权。
	if permission.ParseList(raw).Has(permission.UserManage) {
		return nil
	}
	return connect.NewError(connect.CodePermissionDenied, errors.New("需要 user:manage 权限"))
}
