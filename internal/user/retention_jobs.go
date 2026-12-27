package user

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/internal/user/retention"
)

// RetentionKeep 各类数据的保留期。
type RetentionKeep struct {
	Failures      time.Duration
	Verifications time.Duration
	Sessions      time.Duration
	Logins        time.Duration
	Mail          time.Duration
}

// RetentionJobs 定期清理的任务清单: 每条规则配上自己的保留期。身份内核的表由它自己清 (RunMaintenance)。
func RetentionJobs(db *gorm.DB, keep RetentionKeep) []retention.Job {
	type kept struct {
		rule repository.RetentionRule
		keep time.Duration
	}
	rules := []kept{
		{repository.RetiredVerifications(), keep.Verifications},
		{repository.SessionRetention(model.Session{}.TableName()), keep.Sessions},
		{repository.LoginRetention(model.LoginRecord{}.TableName()), keep.Logins},
		{repository.MailDeliveryRetention(model.MailDelivery{}.TableName()), keep.Mail},
	}
	for _, rule := range repository.RetiredFailures() {
		rules = append(rules, kept{rule, keep.Failures})
	}
	jobs := make([]retention.Job, 0, len(rules))
	for _, r := range rules {
		rule := r.rule
		jobs = append(jobs, retention.Job{
			Name: rule.Name,
			Keep: r.keep,
			Purge: func(ctx context.Context, cutoff time.Time) (int64, error) {
				return rule.Purge(ctx, db, cutoff)
			},
		})
	}
	return jobs
}
