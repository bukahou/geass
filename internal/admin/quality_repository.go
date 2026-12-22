package admin

import (
	"context"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bukahou/geass/pkg/gormdb"
)

// 画质的查询。规则都在 quality_rule.go, 这里只把数取齐: 作品清单、各集量到的数、库里的标记, 三条各扫一张 (组) 表。

// idsByType 把一批作品按类型分开。
func idsByType(refs []workRef) map[string][]int64 {
	out := map[string][]int64{}
	for _, ref := range refs {
		out[ref.MediaType] = append(out[ref.MediaType], ref.ID)
	}
	return out
}

// refsCondition 「是这些作品之一」的条件; refs 为空 = 不限。
func refsCondition(refs []workRef) sqlCondition {
	if len(refs) == 0 {
		return sqlCondition{sql: "TRUE"}
	}
	ids := idsByType(refs)
	var (
		out   sqlCondition
		parts []string
	)
	for _, t := range mediaTables {
		if len(ids[t.Type]) > 0 {
			parts = append(parts, "(media_type = ? AND media_id IN ?)")
			out.args = append(out.args, t.Type, ids[t.Type])
		}
	}
	out.sql = "(" + strings.Join(parts, " OR ") + ")"
	return out
}

// loadQualities 作品的画质与标记 (注册表顺序, 同类按编号)。refs 为空 = 全部看画质的作品; 点名的里面不在片库的不会出现在结果里。
func (r *Repository) loadQualities(ctx context.Context, refs []workRef) ([]workQuality, error) {
	var (
		works    []workQuality
		episodes map[workRef][]episodeMeasure
		marks    []qualityIssueRow
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		works, err = r.listQualityWorks(gctx, refs)
		return err
	})
	g.Go(func() (err error) {
		episodes, err = r.listEpisodeMeasures(gctx, refs)
		return err
	})
	g.Go(func() (err error) {
		marks, err = r.listQualityIssues(gctx, refs, false)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	latest := latestMarks(marks)
	for i := range works {
		w := &works[i]
		if !w.Audio {
			w.measure(episodes[w.workRef])
		}
		w.Marked = latest[w.workRef]
	}
	return works, nil
}

// listQualityWorks 看画质的作品, 连同放在媒体表里的那些数 (音频的码率与时长、里番的片源码率、登记的片长与清晰度)。
func (r *Repository) listQualityWorks(ctx context.Context, refs []workRef) ([]workQuality, error) {
	ids := idsByType(refs)
	var (
		parts []string
		args  []any
	)
	for i, t := range mediaTables {
		q := t.Quality
		if q.Kind == qualityNone || (len(refs) > 0 && len(ids[t.Type]) == 0) {
			continue
		}
		number := func(col string) string {
			if col == "" {
				return "0"
			}
			return "COALESCE(m.`" + col + "`,0)"
		}
		resolution := "''"
		if q.ResolutionCol != "" {
			resolution = ciText("COALESCE(m.`" + q.ResolutionCol + "`,'')")
		}
		where := "TRUE"
		if len(refs) > 0 {
			where = "m.id IN ?"
			args = append(args, ids[t.Type])
		}
		parts = append(parts, fmt.Sprintf(`SELECT '%s' AS media_type, %d AS type_order, m.id, %s AS added_at, %t AS audio, %s AS bitrate_k, %s AS seconds,
  %s AS source_bitrate_k, %s AS registered_episodes, %s * 60 AS registered_seconds, %s AS registered_resolution FROM `+"`%s`"+` m WHERE %s`,
			t.Type, i, t.createdAtSiteExpr(), q.Kind == qualityAudio, number(q.BitrateCol), number(q.DurationCol),
			number(q.SourceBitrateCol), number(t.profile().Count), number(q.RuntimeCol), resolution, t.Table, where))
	}
	if len(parts) == 0 {
		return nil, nil
	}
	var rows []struct {
		MediaType            string
		ID                   int64
		AddedAt              *time.Time
		Audio                bool
		BitrateK             int32
		Seconds              int32
		SourceBitrateK       int32
		RegisteredEpisodes   int32
		RegisteredSeconds    int32
		RegisteredResolution string
	}
	q := "SELECT * FROM (" + strings.Join(parts, "\nUNION ALL\n") + ") w ORDER BY type_order, id"
	if err := r.db.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询看画质的作品失败: %w", err)
	}
	out := make([]workQuality, 0, len(rows))
	for _, row := range rows {
		w := workQuality{
			workRef: workRef{MediaType: row.MediaType, ID: row.ID}, Audio: row.Audio, SourceBitrateK: row.SourceBitrateK,
			RegisteredEpisodes: row.RegisteredEpisodes, RegisteredSeconds: row.RegisteredSeconds, RegisteredResolution: row.RegisteredResolution,
		}
		if row.AddedAt != nil {
			w.AddedAt = *row.AddedAt
		}
		if row.Audio {
			w.Measured, w.BitrateK, w.Seconds = row.BitrateK > 0, row.BitrateK, row.Seconds
		}
		out = append(out, w)
	}
	return out, nil
}

// listEpisodeMeasures 各集量到的数, 按集号排好。
func (r *Repository) listEpisodeMeasures(ctx context.Context, refs []workRef) (map[workRef][]episodeMeasure, error) {
	cond := refsCondition(refs)
	var rows []struct {
		MediaType      string
		MediaID        int64
		Episode        int32
		Width          int32
		Height         int32
		BitrateK       int32
		SourceBitrateK int32
		Seconds        int32
		MeasuredAt     time.Time
	}
	err := r.db.WithContext(ctx).Raw(`
SELECT media_type, media_id, episode, COALESCE(width,0) AS width, COALESCE(height,0) AS height, COALESCE(bitrate_k,0) AS bitrate_k,
       COALESCE(source_bitrate_k,0) AS source_bitrate_k, duration_s AS seconds, measured_at
FROM media_quality WHERE `+cond.sql+` ORDER BY media_type, media_id, episode`, cond.args...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询量到的画质失败: %w", err)
	}
	out := make(map[workRef][]episodeMeasure, len(rows))
	for _, row := range rows {
		ref := workRef{MediaType: row.MediaType, ID: row.MediaID}
		// 片源码率放在媒体表里的类型 (里番), 这张表里就算写了也不认: 一个事实只有一处
		if t, err := lookupMediaTable(row.MediaType); err == nil && t.Quality.SourceBitrateCol != "" {
			row.SourceBitrateK = 0
		}
		out[ref] = append(out[ref], episodeMeasure{
			Episode: row.Episode, Width: row.Width, Height: row.Height, BitrateK: row.BitrateK, SourceBitrateK: row.SourceBitrateK,
			Seconds: row.Seconds, MeasuredAt: gormdb.DatetimeUTC(row.MeasuredAt),
		})
	}
	return out, nil
}
