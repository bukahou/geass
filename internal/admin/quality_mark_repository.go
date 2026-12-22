package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 画质标记的读写 (media_issues 里 issue_type = 'low_quality' 的行)。

// qualityIssueType 画质标记在 media_issues 里的种类; 其他种类后台不读也不写。
const qualityIssueType = "low_quality"

// qualityResolutionAccepted 「就这样」写在 resolution 里的值。
const qualityResolutionAccepted = "accepted"

// qualityIssueRow media_issues 里的一行画质标记。
type qualityIssueRow struct {
	ID         int64
	MediaType  string
	MediaID    int64
	Detail     string
	DetectedBy string
	DetectedAt time.Time
	ResolvedAt *time.Time
	Resolution string
}

func (i qualityIssueRow) ref() workRef { return workRef{MediaType: i.MediaType, ID: i.MediaID} }

// mark 这一行是什么标记; 已解决但不是「就这样」的 (别处修好的) 不是标记, 给 nil。
func (i qualityIssueRow) mark() *qualityMarkRow {
	out := qualityMarkRow{Mark: markReplace, At: i.DetectedAt}
	if i.ResolvedAt != nil {
		if i.Resolution != qualityResolutionAccepted {
			return nil
		}
		out.Mark, out.At = markAccepted, *i.ResolvedAt
	}
	// 不是后台写的明细不一定是 JSON, 当成没有记
	var snapshot qualitySnapshot
	if json.Unmarshal([]byte(i.Detail), &snapshot) == nil {
		out.Snapshot = &snapshot
	}
	return &out
}

// listQualityIssues 库里的画质标记, 按编号。forUpdate 只在事务里用: 读到的是已提交的最新值, 并锁住这些行。
func (r *Repository) listQualityIssues(ctx context.Context, refs []workRef, forUpdate bool) ([]qualityIssueRow, error) {
	cond := refsCondition(refs)
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE"
	}
	var rows []qualityIssueRow
	err := r.db.WithContext(ctx).Raw(`
SELECT id, media_type, media_id, COALESCE(detail,'') AS detail, detected_by, detected_at, resolved_at, COALESCE(resolution,'') AS resolution
FROM media_issues WHERE issue_type = ? AND `+cond.sql+` ORDER BY id`+lock, append([]any{qualityIssueType}, cond.args...)...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询画质标记失败: %w", err)
	}
	return rows, nil
}

// latestMarks 每部作品最近的一个标记。后台自己只留一行; 别处写进来的可能有多行, 取时间最新的。
func latestMarks(rows []qualityIssueRow) map[workRef]*qualityMarkRow {
	out := map[workRef]*qualityMarkRow{}
	for _, row := range rows {
		m := row.mark()
		if m == nil {
			continue
		}
		if have := out[row.ref()]; have == nil || !m.At.Before(have.At) {
			out[row.ref()] = m
		}
	}
	return out
}

// inTransaction 在一个事务里跑 fn; fn 报错就整个回滚。
func (r *Repository) inTransaction(ctx context.Context, fn func(tx *Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(db *gorm.DB) error { return fn(&Repository{db: db}) })
}

// holdQualityMarks 占住这些作品的标记, 直到事务结束: 别人同时标同一部要等这个事务完了才能继续。
//
// 做法是各插一行未解决的占位 (已有未解决的那行就占住它): uk_open_issue 保证一部作品只有一行未解决的。
// 占位行的 detected_by 是 holder, 事务里要么换成真的标记, 要么删掉。
func (r *Repository) holdQualityMarks(ctx context.Context, refs []workRef, holder string, at time.Time) error {
	var (
		rows []string
		args []any
	)
	for _, ref := range refs {
		rows = append(rows, "(?,?,?,0,?,?)")
		args = append(args, ref.MediaType, ref.ID, qualityIssueType, holder, at)
	}
	err := r.db.WithContext(ctx).Exec("INSERT INTO media_issues (media_type, media_id, issue_type, blocking, detected_by, detected_at) VALUES "+
		strings.Join(rows, ",")+" ON DUPLICATE KEY UPDATE id = media_issues.id", args...).Error
	if err != nil {
		return fmt.Errorf("占住画质标记失败: %w", err)
	}
	return nil
}

// newQualityMark 要写进去的一个标记。
type newQualityMark struct {
	Ref      workRef
	Mark     qualityMark
	Snapshot qualitySnapshot
}

// replaceQualityIssues 删掉 drop 这几行, 写入新的标记。
func (r *Repository) replaceQualityIssues(ctx context.Context, drop []int64, marks []newQualityMark, at time.Time) error {
	db := r.db.WithContext(ctx)
	if len(drop) > 0 {
		if err := db.Exec("DELETE FROM media_issues WHERE issue_type = ? AND id IN ?", qualityIssueType, drop).Error; err != nil {
			return fmt.Errorf("删掉旧的画质标记失败: %w", err)
		}
	}
	if len(marks) == 0 {
		return nil
	}
	var (
		rows []string
		args []any
	)
	for _, m := range marks {
		detail, err := json.Marshal(m.Snapshot)
		if err != nil {
			return fmt.Errorf("画质明细写不成 JSON: %w", err)
		}
		var resolvedAt, resolution any
		if m.Mark == markAccepted {
			resolvedAt, resolution = at, qualityResolutionAccepted
		}
		rows = append(rows, "(?,?,?,0,?,?,?,?,?)")
		args = append(args, m.Ref.MediaType, m.Ref.ID, qualityIssueType, string(detail), qualityMarkedBy, at, resolvedAt, resolution)
	}
	err := db.Exec("INSERT INTO media_issues (media_type, media_id, issue_type, blocking, detail, detected_by, detected_at, resolved_at, resolution) VALUES "+
		strings.Join(rows, ","), args...).Error
	if err != nil {
		return fmt.Errorf("写入画质标记失败: %w", err)
	}
	return nil
}
