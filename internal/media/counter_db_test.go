package media

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/anime"
	"github.com/bukahou/geass/internal/media/av"
	"github.com/bukahou/geass/internal/media/clip"
	"github.com/bukahou/geass/internal/media/drama"
	"github.com/bukahou/geass/internal/media/movie"
	"github.com/bukahou/geass/internal/media/threed"
	"github.com/bukahou/geass/internal/media/uraanime"
	"github.com/bukahou/geass/internal/testdb"
)

// counterRepository 各类作品的计数。
type counterRepository interface {
	IncrementViewCount(ctx context.Context, id int64) error
	IncrementFavoriteCount(ctx context.Context, id int64) error
	DecrementFavoriteCount(ctx context.Context, id int64) error
}

// 播放、收藏的计数加减时, updated_at 不变: 主站拿它当「站内最近更新」显示, 有人看了一下不是出了新集。
func TestDB_计数不动更新时间(t *testing.T) {
	db := testdb.OpenIsolated(t, "anime", "av", "drama", "movie", "ura_anime", "threed", "clip")
	for table, tc := range map[string]struct {
		insert string
		repo   counterRepository
	}{
		"anime":     {"(id, title_cn, cover_url, media_folder, updated_at) VALUES (1, '一', '', '/1/', '2030-01-02 03:04:05')", anime.NewRepository(db)},
		"av":        {"(id, code, title, actress, cover_url, media_folder, updated_at) VALUES (1, 'X-1', '一', '甲', '', '/1/', '2030-01-02 03:04:05')", av.NewRepository(db)},
		"drama":     {"(id, title_cn, cover_url, media_folder, updated_at) VALUES (1, '一', '', '/1/', '2030-01-02 03:04:05')", drama.NewRepository(db)},
		"movie":     {"(id, title_cn, media_folder, updated_at) VALUES (1, '一', '/1/', '2030-01-02 03:04:05')", movie.NewRepository(db)},
		"ura_anime": {"(id, title_jp, cover_url, media_folder, updated_at) VALUES (1, '一', '', '/1/', '2030-01-02 03:04:05')", uraanime.NewRepository(db)},
		"threed":    {"(id, title, media_folder, updated_at) VALUES (1, '一', '/1/', '2030-01-02 03:04:05')", threed.NewRepository(db)},
		"clip":      {"(id, title, media_folder, updated_at) VALUES (1, '一', '/1/', '2030-01-02 03:04:05')", clip.NewRepository(db)},
	} {
		if err := db.Exec("INSERT INTO " + table + " " + tc.insert).Error; err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		for _, step := range []struct {
			name            string
			do              func(context.Context, int64) error
			views, favorite int64
		}{
			{"播放", tc.repo.IncrementViewCount, 1, 0},
			{"收藏", tc.repo.IncrementFavoriteCount, 1, 1},
			{"取消收藏", tc.repo.DecrementFavoriteCount, 1, 0},
			{"减到 0 为止", tc.repo.DecrementFavoriteCount, 1, 0},
		} {
			if err := step.do(ctx, 1); err != nil {
				t.Fatalf("%s %s: %v", table, step.name, err)
			}
			views, favorites, updatedAt := counters(t, db, table)
			if views != step.views || favorites != step.favorite {
				t.Errorf("%s %s之后应为 %d / %d, 实际 %d / %d", table, step.name, step.views, step.favorite, views, favorites)
			}
			if updatedAt != "2030-01-02 03:04:05" {
				t.Errorf("%s %s之后更新时间变成了 %s", table, step.name, updatedAt)
			}
		}
	}
}

func counters(t *testing.T, db *gorm.DB, table string) (views, favorites int64, updatedAt string) {
	t.Helper()
	if err := db.Raw("SELECT view_count, favorite_count, DATE_FORMAT(updated_at,'%Y-%m-%d %H:%i:%s') FROM "+table+" WHERE id = 1").Row().Scan(&views, &favorites, &updatedAt); err != nil {
		t.Fatal(err)
	}
	return views, favorites, updatedAt
}
