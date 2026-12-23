package operationlog

// 账号与登录类操作: 由 user 服务写、admin 服务读, 名字与改前改后的形状是两边的约定, 只在这里定。

const (
	ActionPermissionGrant  = "user.permission_grant"
	ActionPermissionRevoke = "user.permission_revoke"
	ActionStatusChange     = "user.status"
	ActionDeviceRevoke     = "user.device_revoke"
	ActionDeviceRevokeAll  = "user.device_revoke_all"
	ActionLockoutRelease   = "user.lockout_release"
)

// 对象的种类 (作品以外的)。
const (
	TargetUser    = "user"    // ID 是账号编号
	TargetAddress = "address" // ID 是 IP 地址
)

// PermissionState 有没有这一项权限。
type PermissionState struct {
	Permission string `json:"permission"`
	Granted    bool   `json:"granted"`
}

// StatusState 账号状态 (active / inactive / banned)。
type StatusState struct {
	Status string `json:"status"`
}

// DevicesState 登录中的设备: 单台写名字 (可能认不出, 为空), 全部退出只写几台。
type DevicesState struct {
	Name  string `json:"name,omitempty"`
	Count int    `json:"count"`
}

// LockoutState 登录锁定与当时的失败次数。
type LockoutState struct {
	Locked   bool `json:"locked"`
	Failures int  `json:"failures"`
}
