package model

import "github.com/bukahou/geass-v3/pkg/binuuid"

import "time"

// Identity 对应 identities 表: 上游身份 → geass 账号的映射。
//
// # subject 是什么
//
// akasha 签给 geass 的 pairwise sub。"pairwise"意味着它【只对 geass 有效】——
// 同一个人在 atlhyper / atlantis 拿到的是完全不同的值。所以:
//
//   - 可以写进本表, 作为唯一的身份键
//   - 绝不可外传, 也绝不可拿去跟其他应用的标识比对 (比不出任何东西)
//
// # 一个上游身份永远只对应一个账号
//
// (provider, subject) 上有唯一索引。不做"按邮箱认亲到已有账号"——
// 那等于把安全责任委托给上游: 接 N 个上游时, 只要其中一个的邮箱验证有漏洞,
// 账号体系就被打穿 (Sign-in-with-X 账号接管)。
//
// 副产品: geass 侧不需要区分"全新用户"与"已有密码账号的人第一次用第三方登录"
// —— 两者看到的信息完全相同 (identities 查不到), 处理也完全相同。
type Identity struct {
	ID     int64      `gorm:"column:id;primaryKey"`
	UserID binuuid.ID `gorm:"column:user_id"`
	// Provider 固定 akasha; 预留将来直连其他 IdP 的可能。
	Provider  string    `gorm:"column:provider"`
	Subject   string    `gorm:"column:subject"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (Identity) TableName() string { return "identities" }

// ProviderAkasha 当前唯一的上游。
//
// 这个值会写进 identities.provider 并参与唯一索引 —— 改它等于把所有已建立的
// 身份关联作废 (老用户下次登录会被当成新人, 建出第二个账号)。
const ProviderAkasha = "akasha"
