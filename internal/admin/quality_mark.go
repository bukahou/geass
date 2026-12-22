package admin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/gormdb"
)

const (
	qualityMarkLimit    = 500             // 一次最多标多少部; 随画质页下发
	qualityMarkedBy     = "admin_console" // media_issues.detected_by; 具体是谁在 admin_operations 里
	qualityMarkAction   = "quality.mark"
	qualityMarkAttempts = 3 // 与别的事务撞上时, 一共试几次
	refusedWorksListed  = 5 // 标不了的作品最多点名几部
)

// ErrWriteDenied 后台连数据库的账号不能写。
var ErrWriteDenied = errors.New("没有保存: 后台连数据库的账号没有写权限")

// MarkResult 标了多少部。
type MarkResult struct{ Changed, Unchanged int32 }

// markState 操作记录里改前改后的样子。
type markState struct {
	Mark    qualityMark      `json:"mark"`
	Quality *qualitySnapshot `json:"quality,omitempty"`
}

// SetMarks 给一批作品标同一个标记 (markNone = 撤销), 在一个事务里, 每部记一条操作。
// 有一部标不了就一部都不标, 报 invalidQueryError 并点名。已经是这个标记的不动。
func (s *QualityService) SetMarks(ctx context.Context, actor binuuid.ID, mark qualityMark, refs []workRef) (MarkResult, error) {
	refs = slices.Clone(refs)
	// 次序固定: 两批有重叠时按同样的次序占, 不互相等
	slices.SortFunc(refs, func(a, b workRef) int {
		return cmp.Or(strings.Compare(a.MediaType, b.MediaType), cmp.Compare(a.ID, b.ID))
	})
	refs = slices.Compact(refs)
	if len(refs) == 0 {
		return MarkResult{}, invalidQueryError("没有选作品")
	}
	if len(refs) > qualityMarkLimit {
		return MarkResult{}, invalidQueryError(fmt.Sprintf("一次最多标 %d 部, 这次是 %d 部", qualityMarkLimit, len(refs)))
	}
	works, err := s.markable(ctx, refs, mark)
	if err != nil {
		return MarkResult{}, err
	}
	operationID, err := binuuid.New()
	if err != nil {
		return MarkResult{}, fmt.Errorf("生成操作编号失败: %w", err)
	}
	batch := operationBatch{ID: operationID, Actor: actor, Action: qualityMarkAction}

	for attempt := 1; ; attempt++ {
		batch.Targets = nil
		err = s.repo.inTransaction(ctx, func(tx *Repository) error { return tx.applyQualityMark(ctx, &batch, mark, refs, works, s.now) })
		if err == nil || attempt == qualityMarkAttempts || !gormdb.IsTransactionConflict(err) {
			break
		}
	}
	if gormdb.IsWriteDenied(err) {
		slog.ErrorContext(ctx, "画质标记没有保存: 连库账号没有写权限", "err", err)
		return MarkResult{}, ErrWriteDenied
	}
	if err != nil {
		return MarkResult{}, err
	}
	changed := len(batch.Targets)
	slog.InfoContext(ctx, "画质标记已保存", "operation_id", operationID, "mark", mark, "changed", changed, "unchanged", len(refs)-changed)
	return MarkResult{Changed: int32(changed), Unchanged: int32(len(refs) - changed)}, nil
}

// markable 取这些作品的画质; 有标不了的 (类型不对 / 不在片库 / 还没量) 就报错并点名。撤销不要求量过。
func (s *QualityService) markable(ctx context.Context, refs []workRef, mark qualityMark) (map[workRef]workQuality, error) {
	var refused []string
	for _, ref := range refs {
		if t, err := lookupMediaTable(ref.MediaType); err != nil {
			refused = append(refused, ref.String()+" 不认识的类型")
		} else if t.Quality.Kind == qualityNone {
			refused = append(refused, ref.String()+" 这一类不看画质")
		}
	}
	works := map[workRef]workQuality{}
	if len(refused) == 0 {
		loaded, err := s.repo.loadQualities(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, w := range loaded {
			works[w.workRef] = w
		}
		for _, ref := range refs {
			if w, ok := works[ref]; !ok {
				refused = append(refused, ref.String()+" 不在片库里")
			} else if !w.Measured && mark != markNone {
				refused = append(refused, ref.String()+" 还没量过")
			}
		}
	}
	if len(refused) == 0 {
		return works, nil
	}
	text := strings.Join(refused[:min(len(refused), refusedWorksListed)], "；")
	if more := len(refused) - refusedWorksListed; more > 0 {
		text += fmt.Sprintf("；还有 %d 部", more)
	}
	return nil, invalidQueryError("一部都没有标：" + text)
}

// applyQualityMark 在事务里把 refs 都改成 mark, 改到的作品记进 batch。
// 先占住再读: 两个人同时标同一部时, 后一个看到的是前一个标完的样子。
func (r *Repository) applyQualityMark(ctx context.Context, batch *operationBatch, mark qualityMark, refs []workRef, works map[workRef]workQuality, now func() time.Time) error {
	holder := "hold:" + batch.ID.String()[24:]
	if err := r.holdQualityMarks(ctx, refs, holder, now()); err != nil {
		return err
	}
	// 占住之后才取时间: 等过别人的话, 记下的时间要在那个人之后, 操作记录按时间排才接得上
	batch.At = now()
	markedAt := batch.At.Truncate(time.Second) // 列只存到秒; 不先截掉, 库会四舍五入到下一秒
	rows, err := r.listQualityIssues(ctx, refs, true)
	if err != nil {
		return err
	}
	var (
		drop     []int64
		existing []qualityIssueRow
	)
	for _, row := range rows {
		if row.DetectedBy == holder {
			drop = append(drop, row.ID)
		} else {
			existing = append(existing, row)
		}
	}
	current := latestMarks(existing)
	changed := map[workRef]bool{}
	var add []newQualityMark
	for _, ref := range refs {
		w := works[ref]
		w.Marked = current[ref]
		before := w.mark()
		if before == mark {
			continue
		}
		changed[ref] = true
		snapshot := w.snapshot()
		if mark != markNone {
			add = append(add, newQualityMark{Ref: ref, Mark: mark, Snapshot: snapshot})
		}
		batch.Targets = append(batch.Targets, operationTarget{
			Type: ref.MediaType, ID: fmt.Sprint(ref.ID), Before: markState{Mark: before}, After: markState{Mark: mark, Quality: &snapshot},
		})
	}
	for _, row := range existing {
		// 不是标记的那些 (别处修好的历史) 不动
		if changed[row.ref()] && row.mark() != nil {
			drop = append(drop, row.ID)
		}
	}
	if err := r.replaceQualityIssues(ctx, drop, add, markedAt); err != nil {
		return err
	}
	return recordOperation(ctx, r.db, *batch)
}
