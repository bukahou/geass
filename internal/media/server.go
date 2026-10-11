// Package media 是 media 服务的协调器层。
//
// 职责: 调各资源子包 (anime/drama/av/album/tag/uraanime) 的 Register 函数,
// 把所有 handler 装配到一个 mux 上。不持有业务逻辑, 不知道资源内部如何装配。
//
// 加新资源工作流:
//  1. 写 internal/media/<resource>/register.go (Deps + Register 函数)
//  2. 在本文件 RegisterAllHandlers 内追加一行 <resource>.Register(...)
//
// main.go 调用本包后, 业务装配链就完成了。
package media

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/album"
	"github.com/bukahou/geass/internal/media/anime"
	"github.com/bukahou/geass/internal/media/av"
	"github.com/bukahou/geass/internal/media/clip"
	"github.com/bukahou/geass/internal/media/drama"
	"github.com/bukahou/geass/internal/media/movie"
	"github.com/bukahou/geass/internal/media/music"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/media/tag"
	"github.com/bukahou/geass/internal/media/threed"
	"github.com/bukahou/geass/internal/media/uraanime"
	"github.com/bukahou/geass/internal/media/voice"
	"github.com/bukahou/geass/pkg/cache"
)

// RegisterAllHandlers 装配 media 服务所有资源到 mux。
//
// 已注册资源 (10): anime / drama / av / uraanime / threed / clip / album / voice / music / tag
//
// 注: tag 无 URL 拼接需求, Register 签名不含 urlBuilder
// (ISP 原则自然体现, 不假装所有 domain 依赖统一)。
func RegisterAllHandlers(mux *http.ServeMux, db *gorm.DB, urlBuilder *shared.URLBuilder, c cache.Cache, ttl shared.CacheTTL) {
	anime.Register(mux, db, urlBuilder, c, ttl)
	drama.Register(mux, db, urlBuilder, c, ttl)
	av.Register(mux, db, urlBuilder, c, ttl)
	uraanime.Register(mux, db, urlBuilder, c, ttl)
	threed.Register(mux, db, urlBuilder, c, ttl)
	clip.Register(mux, db, urlBuilder, c, ttl)
	movie.Register(mux, db, urlBuilder, c, ttl)
	album.Register(mux, db, urlBuilder, c, ttl)
	voice.Register(mux, db, urlBuilder)
	// ⚠️ music 读【新表】music_*, 与上面的 album (读旧表 albums/tracks, 只给 v1/web) 并存。
	// 旧表以后要删, 那时 album 一并退役。⛔ 在那之前不要把两边合并。
	music.Register(mux, db, urlBuilder)
	tag.Register(mux, db, c, ttl)
}
