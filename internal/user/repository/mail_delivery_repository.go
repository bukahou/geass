package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
)

// MailDeliveryRepository 寄信的记录 (mail_deliveries)。
type MailDeliveryRepository struct{ db *gorm.DB }

// NewMailDeliveryRepository 构造。
func NewMailDeliveryRepository(db *gorm.DB) *MailDeliveryRepository {
	return &MailDeliveryRepository{db: db}
}

// Insert 记一封。
func (r *MailDeliveryRepository) Insert(ctx context.Context, d *model.MailDelivery) error {
	if err := r.db.WithContext(ctx).Create(d).Error; err != nil {
		return fmt.Errorf("记一封信成没成失败: %w", err)
	}
	return nil
}

// CountSince since 起寄出几封、没寄出几封。
func (r *MailDeliveryRepository) CountSince(ctx context.Context, since time.Time) (sent, failed int64, err error) {
	var row struct{ Total, Failed int64 }
	err = r.db.WithContext(ctx).Raw("SELECT COUNT(*) AS total, COUNT(failure) AS failed FROM mail_deliveries WHERE sent_at >= ?", since).Scan(&row).Error
	if err != nil {
		return 0, 0, fmt.Errorf("数寄信记录失败: %w", err)
	}
	return row.Total - row.Failed, row.Failed, nil
}

// LastSent 最近寄出的一封是什么时候; 一封都没有时 found 为 false。
func (r *MailDeliveryRepository) LastSent(ctx context.Context) (at time.Time, found bool, err error) {
	var row model.MailDelivery
	err = r.db.WithContext(ctx).Where("failure IS NULL").Order("sent_at DESC, id DESC").Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("查最近寄出的一封失败: %w", err)
	}
	return row.SentAt, true, nil
}

// RecentFailures since 起没寄出的最近 limit 条, 新的在前。
func (r *MailDeliveryRepository) RecentFailures(ctx context.Context, since time.Time, limit int) ([]model.MailDelivery, error) {
	var rows []model.MailDelivery
	err := r.db.WithContext(ctx).Where("failure IS NOT NULL AND sent_at >= ?", since).Order("sent_at DESC, id DESC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查没寄出的信失败: %w", err)
	}
	return rows, nil
}
