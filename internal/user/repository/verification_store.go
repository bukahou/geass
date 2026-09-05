package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/pkg/localauth"
)

// NewVerificationStore 返回 localauth.VerificationStore 的落库实现 (verification_tokens 表)。
func NewVerificationStore(db *gorm.DB) localauth.VerificationStore {
	return &verificationStore{db: db}
}

type verificationStore struct {
	db *gorm.DB
}

// Issue 写一条新码。⭐ 先作废同 (subject, purpose) 的未消费行 —— 一人一码。
//
// ⚠️ "作废"用的是 consumed_at = now, 不是 DELETE: 留着行能看到"这个地址被要了几次码",
// 而那是发码限流之外另一条可观测的线索。
func (s *verificationStore) Issue(ctx context.Context, rec localauth.VerificationRecord, hash []byte) (string, error) {
	now := time.Now()
	var id int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.VerificationToken{}).
			Where("purpose = ? AND subject = ? AND consumed_at IS NULL", string(rec.Purpose), rec.Subject).
			Update(model.ColVerifConsumedAt, now).Error; err != nil {
			return fmt.Errorf("作废旧验证码失败: %w", err)
		}
		row := &model.VerificationToken{
			Purpose:      string(rec.Purpose),
			Subject:      rec.Subject,
			VerifierHash: hash,
			ExpiresAt:    rec.ExpiresAt,
		}
		if rec.Payload != "" {
			p := rec.Payload
			row.Payload = &p
		}
		if err := tx.Create(row).Error; err != nil {
			return fmt.Errorf("写入验证码失败: %w", err)
		}
		id = row.ID
		return nil
	})
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(id, 10), nil
}

func (s *verificationStore) FindPending(
	ctx context.Context, purpose localauth.TokenPurpose, subject string,
) (localauth.VerificationRecord, []byte, bool, error) {
	var row model.VerificationToken
	err := s.db.WithContext(ctx).
		Where("purpose = ? AND subject = ? AND consumed_at IS NULL AND expires_at > ?",
			string(purpose), subject, time.Now()).
		Order("id DESC").
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return localauth.VerificationRecord{}, nil, false, nil
	}
	if err != nil {
		return localauth.VerificationRecord{}, nil, false, fmt.Errorf("查询验证码失败: %w", err)
	}
	rec := localauth.VerificationRecord{
		ID: strconv.FormatInt(row.ID, 10), Purpose: purpose, Subject: subject,
		Attempts: row.Attempts, ExpiresAt: row.ExpiresAt,
	}
	if row.Payload != nil {
		rec.Payload = *row.Payload
	}
	return rec, row.VerifierHash, true, nil
}

// BumpAttempts 原子 +1 并读回。
func (s *verificationStore) BumpAttempts(ctx context.Context, id string) (int, error) {
	if err := s.db.WithContext(ctx).Model(&model.VerificationToken{}).
		Where("id = ?", id).
		Update(model.ColVerifAttempts, gorm.Expr(model.ColVerifAttempts+" + 1")).Error; err != nil {
		return 0, fmt.Errorf("累计验证码失败次数失败: %w", err)
	}
	var n int
	if err := s.db.WithContext(ctx).Model(&model.VerificationToken{}).
		Where("id = ?", id).Pluck(model.ColVerifAttempts, &n).Error; err != nil {
		return 0, fmt.Errorf("读回验证码失败次数失败: %w", err)
	}
	return n, nil
}

// Consume 单条原子: 受影响行数 = 1 才算消费成功。⭐ 并发下只有一个赢家。
func (s *verificationStore) Consume(ctx context.Context, id string, at time.Time) (bool, error) {
	res := s.db.WithContext(ctx).Model(&model.VerificationToken{}).
		Where("id = ? AND consumed_at IS NULL", id).
		Update(model.ColVerifConsumedAt, at)
	if res.Error != nil {
		return false, fmt.Errorf("消费验证码失败: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}
