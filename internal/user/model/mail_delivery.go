package model

import "time"

// MailDelivery 对应 mail_deliveries: 寄过的一封信, 成没成。⛔ 不带收件地址、内容与发信服务器回的原文。
type MailDelivery struct {
	ID     int64     `gorm:"column:id;primaryKey"`
	SentAt time.Time `gorm:"column:sent_at"`
	// Kind 哪种信, 见 mailer 的 kindOf
	Kind   string `gorm:"column:kind"`
	Locale string `gorm:"column:locale"`
	// Failure 没寄出的原因大类 (mailer.FailureReason); nil = 寄出了
	Failure *string `gorm:"column:failure"`
}

func (MailDelivery) TableName() string { return "mail_deliveries" }
