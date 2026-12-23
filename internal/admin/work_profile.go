package admin

import (
	"fmt"

	"github.com/bukahou/geass/internal/mediatype"
)

// workProfile 作品页与详情侧板要用的列: 副标题写什么、搜哪些列、资料里列哪些。
// 每个注册类型一份 (workProfiles); 列名逐表照 information_schema 写, 落库测试会把每一列都查到。
type workProfile struct {
	// Byline: 副标题里的人或公司。
	Byline string
	// Code: 番号列; 空 = 没有番号。
	Code string
	// Count: 副标题里的集数 / 曲目, 大于 1 才写。空 = 不写。
	Count     string
	CountUnit string
	// Search: 搜索的列 (主标题不用写, 总会搜)。
	Search []string
	// SearchExtra: 不在媒体表上的搜索条件, 恰好一个占位符。
	SearchExtra string
	// Facts: 侧板「资料」的各行, 按显示顺序。能在后台改的用 fieldFact (叫法、选项的中文都来自字段清单), 其余在这里写。
	Facts []workFact
}

// workFact 资料里的一行。
type workFact struct {
	Label string
	// Expr: 取成文字的 SQL 表达式 (媒体表别名 m); NULL 或空串 = 没填, 不列这一行。
	Expr string
	// Unit: 跟在值后面的单位。
	Unit string
	// Display: 库里的值怎么显示; nil = 原样。
	Display func(value string) string
}

func textFact(label, col string) workFact {
	return workFact{Label: label, Expr: fmt.Sprintf("CAST(m.`%s` AS CHAR)", col)}
}

// numberFact 数量或评分: 0 和没填一样, 不列。
func numberFact(label, col, unit string) workFact {
	return workFact{Label: label, Expr: fmt.Sprintf("CAST(NULLIF(m.`%s`,0) AS CHAR)", col), Unit: unit}
}

//mediatype:except song -- 歌曲是专辑里的一首, 后台不单独列
var workProfiles = map[string]workProfile{
	mediatype.Anime: {
		Byline: "studio", Count: "total_episodes", CountUnit: "集",
		Search: []string{"title_jp", "title_en", "studio", "director"},
		Facts: []workFact{
			fieldFact(mediatype.Anime, "title_jp"), fieldFact(mediatype.Anime, "title_en"), fieldFact(mediatype.Anime, "anime_type"),
			fieldFact(mediatype.Anime, "studio"), fieldFact(mediatype.Anime, "director"), numberFact("集数", "total_episodes", "集"),
			fieldFact(mediatype.Anime, "release_date"), fieldFact(mediatype.Anime, "season"), numberFact("站外评分", "rating", ""),
		},
	},
	mediatype.Movie: {
		Byline: "director",
		Search: []string{"title_original", "director", "writers", "actors"},
		Facts: []workFact{
			fieldFact(mediatype.Movie, "title_original"), fieldFact(mediatype.Movie, "tagline"), fieldFact(mediatype.Movie, "director"),
			fieldFact(mediatype.Movie, "writers"), fieldFact(mediatype.Movie, "actors"), fieldFact(mediatype.Movie, "country"), fieldFact(mediatype.Movie, "language"),
			numberFact("片长", "runtime", "分钟"), fieldFact(mediatype.Movie, "release_date"), numberFact("站外评分", "rating", ""),
		},
	},
	mediatype.Drama: {
		Byline: "director", Count: "total_episodes", CountUnit: "集",
		Search: []string{"title_original", "director", "actors"},
		Facts: []workFact{
			fieldFact(mediatype.Drama, "title_original"), fieldFact(mediatype.Drama, "drama_type"), fieldFact(mediatype.Drama, "director"),
			fieldFact(mediatype.Drama, "actors"), fieldFact(mediatype.Drama, "country"), numberFact("集数", "total_episodes", "集"),
			fieldFact(mediatype.Drama, "release_date"), fieldFact(mediatype.Drama, "end_date"), numberFact("站外评分", "rating", ""),
		},
	},
	mediatype.Album: {
		Byline: "artist_display", Count: "track_count", CountUnit: "首",
		Search:      []string{"artist_display"},
		SearchExtra: "EXISTS (SELECT 1 FROM music_artist artist WHERE artist.id = m.primary_artist_id AND " + ciText("artist.aliases") + " LIKE ?)",
		Facts: []workFact{
			textFact("歌手", "artist_display"), fieldFact(mediatype.Album, "album_type"), fieldFact(mediatype.Album, "category"),
			numberFact("曲目", "track_count", "首"), fieldFact(mediatype.Album, "release_date"),
		},
	},
	mediatype.AV: {
		Byline: "actress", Code: "code",
		Search: []string{"code", "dmm_cid", "title_en", "actress", "maker", "label", "series", "director"},
		Facts: []workFact{
			textFact("番号", "code"), fieldFact(mediatype.AV, "title_en"), fieldFact(mediatype.AV, "actress"), fieldFact(mediatype.AV, "maker"),
			fieldFact(mediatype.AV, "label"), fieldFact(mediatype.AV, "series"), fieldFact(mediatype.AV, "director"), fieldFact(mediatype.AV, "release_date"),
		},
	},
	mediatype.UraAnime: {
		Byline: "maker",
		Search: []string{"dmm_cid", "maker", "label", "series"},
		Facts: []workFact{
			fieldFact(mediatype.UraAnime, "maker"), fieldFact(mediatype.UraAnime, "label"), fieldFact(mediatype.UraAnime, "series"), fieldFact(mediatype.UraAnime, "volume"),
			fieldFact(mediatype.UraAnime, "release_date"), textFact("FANZA 编号", "dmm_cid"),
		},
	},
	mediatype.Threed: {
		Byline: "studio", Count: "total_episodes", CountUnit: "集",
		Search: []string{"dmm_cid", "studio", "series"},
		Facts: []workFact{
			fieldFact(mediatype.Threed, "studio"), fieldFact(mediatype.Threed, "series"), fieldFact(mediatype.Threed, "volume"), numberFact("集数", "total_episodes", "集"),
			fieldFact(mediatype.Threed, "release_date"), textFact("FANZA 编号", "dmm_cid"),
		},
	},
	mediatype.Clip: {
		Byline: "maker", Count: "total_episodes", CountUnit: "集",
		Search: []string{"maker", "actors"},
		Facts: []workFact{
			fieldFact(mediatype.Clip, "maker"), fieldFact(mediatype.Clip, "actors"), numberFact("集数", "total_episodes", "集"), fieldFact(mediatype.Clip, "release_date"),
		},
	},
	mediatype.Voice: {
		Byline: "author",
		Search: []string{"studio", "series", "author", "source_code"},
		Facts: []workFact{
			fieldFact(mediatype.Voice, "studio"), fieldFact(mediatype.Voice, "season"), fieldFact(mediatype.Voice, "series"), fieldFact(mediatype.Voice, "episode_no"),
			fieldFact(mediatype.Voice, "author"), fieldFact(mediatype.Voice, "voice_type"),
		},
	},
}

func (t mediaTable) profile() workProfile { return workProfiles[t.Type] }

// ciText 把一列换成同一种字符集与排序规则。各媒体表的排序规则不同 (movie 区分大小写, drama 是 unicode_ci):
// 不统一的话, 跨类型合并会报「排序规则冲突」, 搜索在电影里会分大小写。
func ciText(expr string) string {
	return "CONVERT(" + expr + " USING utf8mb4) COLLATE utf8mb4_general_ci"
}
