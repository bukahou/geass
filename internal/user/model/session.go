package model

import (
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
)

// Session 对应 geass.user_sessions（2026-09-05 批次二重建）。
//
// # 与旧表的三处结构性差异
//
//	① ⛔ 没有 session_token 列 —— access token【不落库】(§7.5)
//	② refresh 只存 SHA-256 哈希, ⛔ 不存明文
//	③ ⭐ 多一列 prev_refresh_hash —— 重放检测的【归属判定】依据
//
// # ⛔ 为什么删掉 session_token
//
// 旧表存的是完整的 access JWT, 注释写着"审计用"。三条理由都不成立:
//
//	· 它是【活凭证】—— 一次只读的 DB 泄漏直接等于会话劫持
//	· 审计要的是"谁在什么时候登录了", 那是 user_logins 的职责且它已在记;
//	  存整个 token 不增加任何审计信息 (claims 都是我们自己签进去的)
//	· 它还是个静默的过期陷阱: JWT 自带 exp, 而这一列没有任何东西保证两者一致
//
// ⛔ 也不是"改成存哈希" —— access 的全部价值就是【不查库】(自包含验签),
// 存它的哈希等于保留一个没有用途的索引。
type Session struct {
	ID     int64      `gorm:"column:id;primaryKey"`
	UserID binuuid.ID `gorm:"column:user_id"`

	// RefreshHash 是 SHA-256(refresh_token)。⛔ 明文永不入库。
	RefreshHash []byte `gorm:"column:refresh_hash"`

	// PrevRefreshHash 是【上一个】refresh 哈希。
	//
	// ⭐ 两个用处: 宽限内认出「刚被换下的那一把」重新发放 (见 repository.WithReuseGrace);
	// 过了宽限做【归属判定】:
	// 轮换会覆盖 refresh_hash, 于是重放来的旧 token 匹配不到任何行 ——
	// 连"这是谁的会话"都不知道, 就无从吊销。
	//
	// ⚠️ 没有它, 重放检测只能拒绝而【不能反击】:
	//   攻击者偷到 R1 先用 → 合法端拿 R1 来 → 被拒 → 自己重登
	//   → ⛔ 攻击者持有的 R2 完好活到 TTL 结束
	// 也就是说受害者被踢出去而攻击者留下, 正好反了。
	PrevRefreshHash []byte `gorm:"column:prev_refresh_hash"`

	DeviceInfo string `gorm:"column:device_info"`
	// IPAddress ⚠️ 是【解析后的可信 IP】(CF-Connecting-IP),
	// ⛔ 不是 X-Forwarded-For 整条链 —— 那是客户端可伪造的。
	IPAddress string `gorm:"column:ip_address"`
	UserAgent string `gorm:"column:user_agent"`

	ExpiresAt    time.Time `gorm:"column:expires_at"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime"`
	LastActiveAt time.Time `gorm:"column:last_active_at;autoUpdateTime"`
	IsValid      bool      `gorm:"column:is_valid"`

	// AuthenticatedAt 这次登录认证完成的时刻 (续期不改它); nil = 没记。
	AuthenticatedAt *time.Time `gorm:"column:authenticated_at"`
	// Upstream 经哪个上游登录的; nil = 不是经身份内核的第三方登录。
	Upstream *string `gorm:"column:upstream"`
}

func (Session) TableName() string { return "user_sessions" }
