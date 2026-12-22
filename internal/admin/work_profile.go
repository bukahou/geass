package admin

import "fmt"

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
	// Facts: 侧板「资料」的各行, 按显示顺序。
	Facts []workFact
}

// workFact 资料里的一行。
type workFact struct {
	Label string
	// Expr: 取成文字的 SQL 表达式 (媒体表别名 m); NULL 或空串 = 没填, 不列这一行。
	Expr string
	// Unit: 跟在值后面的单位。
	Unit string
	// Names: 库里的枚举值 → 叫法; 不在表里的原样显示。
	Names map[string]string
}

func textFact(label, col string) workFact {
	return workFact{Label: label, Expr: fmt.Sprintf("CAST(m.`%s` AS CHAR)", col)}
}

// numberFact 数量或评分: 0 和没填一样, 不列。
func numberFact(label, col, unit string) workFact {
	return workFact{Label: label, Expr: fmt.Sprintf("CAST(NULLIF(m.`%s`,0) AS CHAR)", col), Unit: unit}
}

func dateFact(label, col string) workFact {
	return workFact{Label: label, Expr: fmt.Sprintf("DATE_FORMAT(m.`%s`,'%%Y-%%m-%%d')", col)}
}

func enumFact(label, col string, names map[string]string) workFact {
	f := textFact(label, col)
	f.Names = names
	return f
}

var (
	animeTypeNames = map[string]string{"TV": "TV", "Movie": "剧场版", "OVA": "OVA", "ONA": "ONA", "Special": "特别篇"}
	albumTypeNames = map[string]string{"album": "专辑", "ep": "EP", "single": "单曲", "compilation": "合辑", "soundtrack": "原声", "other": "其他"}
	voiceTypeNames = map[string]string{"audio_drama": "音声剧", "hanmai": "喊麦"}
)

// albumDateExpr 专辑的发行日期可能只知道到年或到月 (date_precision), 不补成 1 月 1 日。
const albumDateExpr = "CASE m.date_precision WHEN 'year' THEN DATE_FORMAT(m.release_date,'%Y')" +
	" WHEN 'month' THEN DATE_FORMAT(m.release_date,'%Y-%m') ELSE DATE_FORMAT(m.release_date,'%Y-%m-%d') END"

var workProfiles = map[string]workProfile{
	"anime": {
		Byline: "studio", Count: "total_episodes", CountUnit: "集",
		Search: []string{"title_jp", "title_en", "studio", "director"},
		Facts: []workFact{
			textFact("日文名", "title_jp"), textFact("英文名", "title_en"), enumFact("形式", "anime_type", animeTypeNames),
			textFact("制作公司", "studio"), textFact("导演", "director"), numberFact("集数", "total_episodes", "集"),
			dateFact("首播", "release_date"), textFact("季度", "season"), numberFact("站外评分", "rating", ""),
		},
	},
	"movie": {
		Byline: "director",
		Search: []string{"title_original", "director", "writers", "actors"},
		Facts: []workFact{
			textFact("原名", "title_original"), textFact("宣传语", "tagline"), textFact("导演", "director"),
			textFact("编剧", "writers"), textFact("演员", "actors"), textFact("国家", "country"), textFact("语言", "language"),
			numberFact("片长", "runtime", "分钟"), dateFact("上映", "release_date"), numberFact("站外评分", "rating", ""),
		},
	},
	"drama": {
		Byline: "director", Count: "total_episodes", CountUnit: "集",
		Search: []string{"title_original", "director", "actors"},
		Facts: []workFact{
			textFact("原名", "title_original"), textFact("分类", "drama_type"), textFact("导演", "director"),
			textFact("演员", "actors"), textFact("国家", "country"), numberFact("集数", "total_episodes", "集"),
			dateFact("首播", "release_date"), dateFact("完结", "end_date"), numberFact("站外评分", "rating", ""),
		},
	},
	"album": {
		Byline: "artist_display", Count: "track_count", CountUnit: "首",
		Search:      []string{"artist_display"},
		SearchExtra: "EXISTS (SELECT 1 FROM music_artist artist WHERE artist.id = m.primary_artist_id AND " + ciText("artist.aliases") + " LIKE ?)",
		Facts: []workFact{
			textFact("歌手", "artist_display"), enumFact("形式", "album_type", albumTypeNames), textFact("分类", "category"),
			numberFact("曲目", "track_count", "首"), {Label: "发行", Expr: albumDateExpr},
		},
	},
	"av": {
		Byline: "actress", Code: "code",
		Search: []string{"code", "dmm_cid", "title_en", "actress", "maker", "label", "series", "director"},
		Facts: []workFact{
			textFact("番号", "code"), textFact("英文标题", "title_en"), textFact("演员", "actress"), textFact("片商", "maker"),
			textFact("厂牌", "label"), textFact("系列", "series"), textFact("导演", "director"), dateFact("发行", "release_date"),
		},
	},
	"ura_anime": {
		Byline: "maker",
		Search: []string{"dmm_cid", "maker", "label", "series"},
		Facts: []workFact{
			textFact("制作", "maker"), textFact("厂牌", "label"), textFact("系列", "series"), textFact("第几卷", "volume"),
			dateFact("发行", "release_date"), textFact("FANZA 编号", "dmm_cid"),
		},
	},
	"threed": {
		Byline: "studio", Count: "total_episodes", CountUnit: "集",
		Search: []string{"dmm_cid", "studio", "series"},
		Facts: []workFact{
			textFact("社团", "studio"), textFact("系列", "series"), textFact("第几卷", "volume"), numberFact("集数", "total_episodes", "集"),
			dateFact("发行", "release_date"), textFact("FANZA 编号", "dmm_cid"),
		},
	},
	"clip": {
		Byline: "maker", Count: "total_episodes", CountUnit: "集",
		Search: []string{"maker", "actors"},
		Facts: []workFact{
			textFact("出品", "maker"), textFact("演员", "actors"), numberFact("集数", "total_episodes", "集"), dateFact("发行", "release_date"),
		},
	},
	"voice": {
		Byline: "author",
		Search: []string{"studio", "series", "author", "source_code"},
		Facts: []workFact{
			textFact("出品方", "studio"), textFact("第几季", "season"), textFact("系列", "series"), textFact("第几集", "episode_no"),
			textFact("作者", "author"), enumFact("形式", "voice_type", voiceTypeNames),
		},
	},
}

func (t mediaTable) profile() workProfile { return workProfiles[t.Type] }

// ciText 把一列换成同一种字符集与排序规则。各媒体表的排序规则不同 (movie 区分大小写, drama 是 unicode_ci):
// 不统一的话, 跨类型合并会报「排序规则冲突」, 搜索在电影里会分大小写。
func ciText(expr string) string {
	return "CONVERT(" + expr + " USING utf8mb4) COLLATE utf8mb4_general_ci"
}
