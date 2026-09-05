package model

import "time"

// VerificationToken 是 6 位验证码的存储行 (§22.3, 批次四)。
//
// ⛔ 明文不入库: verifier_hash = HMAC-SHA256(pepper, purpose|subject|code)。
// 6 位码只有 10^6 个可能, 裸哈希在库泄漏时秒破; pepper 在 K8s Secret 里, 不在库里。
//
// ⚠️ (subject, purpose) 扮演 selector: 一人一码, 重发即作废旧的。
type VerificationToken struct {
	ID           int64      `gorm:"column:id;primaryKey;autoIncrement"`
	Purpose      string     `gorm:"column:purpose"`
	Subject      string     `gorm:"column:subject"`
	Payload      *string    `gorm:"column:payload"`
	VerifierHash []byte     `gorm:"column:verifier_hash"`
	Attempts     int        `gorm:"column:attempts"`
	ExpiresAt    time.Time  `gorm:"column:expires_at"`
	ConsumedAt   *time.Time `gorm:"column:consumed_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;autoCreateTime"`
}

func (VerificationToken) TableName() string { return "verification_tokens" }

// 列名常量 (供拼 SQL 的地方用; schema 一致性测试会核对它们真实存在)。
const (
	ColVerifID         = "id"
	ColVerifPurpose    = "purpose"
	ColVerifSubject    = "subject"
	ColVerifAttempts   = "attempts"
	ColVerifExpiresAt  = "expires_at"
	ColVerifConsumedAt = "consumed_at"
)

// VerificationTokenColumns 供一致性测试穷举。
func VerificationTokenColumns() []string {
	return []string{ColVerifID, ColVerifPurpose, ColVerifSubject, ColVerifAttempts, ColVerifExpiresAt, ColVerifConsumedAt}
}
