package admin

import (
	"fmt"

	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/cache"
)

// mediaTable 描述一个媒体类型在 DB 里的形状。
//
// admin 直连 DB (CQRS 读侧), 各表列名差异必须集中在这一张注册表里 ——
// 散在各条 SQL 里就是七份复制。全部值 2026-08-30 用 information_schema 逐表核实,
// 不是照直觉写的。
type mediaTable struct {
	// Table 是表名。⚠️ history.media_type 的枚举值与表名不完全一致:
	// 枚举是 'album' (单数), 表是 'albums' —— 所以 Type 与 Table 分开存。
	Type  string
	Table string
	// TitleCol 是展示用主标题列 (逐表核实: anime/drama/movie=title_cn,
	// ura_anime=title_jp, av/threed/clip/albums=title)。
	TitleCol string
	// InHistory: 这一类的播放会记进 history。音乐不记, 没有「观看人数」可言,
	// 观看 / 转化率两种排行对它回落到收藏排行。
	InHistory bool
	// CoverCol: 封面列 (各表存的都是相对路径, 音乐专辑的列名不同)。空 = 这一类没有封面 (音声)。
	CoverCol string
	// DescCol / DateCol: 简介列与发行日期列。空 = 表里没有这一列 (AV 没有简介, 音声没有发行日期), 统计资料缺口时不算缺。
	DescCol string
	DateCol string
	// GapExempt: 满足这个条件的作品不参与资料缺口统计 (SQL 条件, 媒体表别名 m)。空 = 这一类全部参与。
	GapExempt string
	// TagTable / TagFK: 标签关联表与其外键列; albums 无标签表, 两者为空。
	TagTable string
	TagFK    string
	// TagType: 这一类的标签库 = tags.tag_type 的哪个值。⚠️ 与 Type 不一定相同 (里番是 lifan); 没有标签表的为空。
	TagType string
	// CacheResource 是 media 缓存 key 里的资源名 (取自 pkg/cache), 按类型清缓存时用它。
	// ⚠️ 与 Type 不一定相同: 里番的 Type 是 ura_anime, 缓存里是 uraanime。
	// 空 = 这一类没有查询缓存 (音乐由 music 包直查 DB): 按类型清时拒绝, 不报「清了 0 个」。
	CacheResource string
	// CreatedAtIsTimestamp: created_at 是 timestamp 列 (存的是时刻本身, 会话时区换算后读出即正确)。
	// false = datetime 列, 存的是 UTC 墙上时间 (入库脚本的会话不设时区), 读出后要经 gormdb.DatetimeUTC 重新解读,
	// 否则按连接串的 loc=Asia/Tokyo 解释会早 9 小时。只有 drama 是 timestamp (information_schema.columns.data_type 核实)。
	CreatedAtIsTimestamp bool
	// BulkFillLimit: 一次最多给多少部填字段; 0 = 与 workEditLimit 相同。
	BulkFillLimit int
	// Quality: 画质的数字从哪里取; 零值 = 这一类不看画质 (音乐)。
	Quality qualitySource
}

// qualityKind 一类作品的画质怎么看。
type qualityKind uint8

const (
	qualityNone  qualityKind = iota // 不看画质
	qualityVideo                    // 看清晰度与码率, 数字在 media_quality
	qualityAudio                    // 只看码率, 码率与时长在媒体表自己的列里
)

// qualitySource 画质的数字从哪里取。一个事实只放一处, 所以各类的来源不同。
type qualitySource struct {
	Kind qualityKind
	// BitrateCol / DurationCol: 只给音频用, 媒体表的码率 (kbps) 与时长 (秒) 列。
	BitrateCol  string
	DurationCol string
	// SourceBitrateCol: 视频的片源码率在媒体表的哪一列; 空 = 在 media_quality.source_bitrate_k。
	SourceBitrateCol string
	// RuntimeCol: 登记的片长 (分钟), 单集的作品拿它比有没有少一截; 空 = 没有可比的。
	RuntimeCol string
	// ResolutionCol: 登记的清晰度 (如 1080p / 2160p), 与量到的不同时提醒; 空 = 不比。
	ResolutionCol string
}

// video 大多数视频类型的画质来源: 全在 media_quality。
var video = qualitySource{Kind: qualityVideo}

// mediaTables 的顺序即 Dashboard 展示顺序。
//
//mediatype:except song -- 歌曲是专辑里的一首, 后台不单独列
var mediaTables = []mediaTable{
	{Type: mediatype.Anime, Table: "anime", TitleCol: "title_cn", InHistory: true, CoverCol: "cover_url", DescCol: "description", DateCol: "release_date", TagTable: "anime_tags", TagFK: "anime_id", TagType: "anime", CacheResource: cache.ResourceAnime, Quality: video},
	{Type: mediatype.Drama, Table: "drama", TitleCol: "title_cn", InHistory: true, CoverCol: "cover_url", DescCol: "description", DateCol: "release_date", TagTable: "drama_tags", TagFK: "drama_id", TagType: "drama", CacheResource: cache.ResourceDrama, CreatedAtIsTimestamp: true, Quality: video},
	{Type: mediatype.AV, Table: "av", TitleCol: "title", InHistory: true, CoverCol: "cover_url", DateCol: "release_date", TagTable: "av_tags", TagFK: "av_id", TagType: "av", CacheResource: cache.ResourceAV, Quality: video},
	{Type: mediatype.UraAnime, Table: "ura_anime", TitleCol: "title_jp", InHistory: true, CoverCol: "cover_url", DescCol: "description", DateCol: "release_date", TagTable: "ura_anime_tags", TagFK: "ura_anime_id", TagType: "lifan", CacheResource: cache.ResourceUraAnime, Quality: qualitySource{Kind: qualityVideo, SourceBitrateCol: "source_bitrate_k"}},
	{Type: mediatype.Movie, Table: "movie", TitleCol: "title_cn", InHistory: true, CoverCol: "cover_url", DescCol: "description", DateCol: "release_date", TagTable: "movie_tags", TagFK: "movie_id", TagType: "movie", CacheResource: cache.ResourceMovie, Quality: qualitySource{Kind: qualityVideo, RuntimeCol: "runtime", ResolutionCol: "resolution"}},
	{Type: mediatype.Threed, Table: "threed", TitleCol: "title", InHistory: true, CoverCol: "cover_url", DescCol: "description", DateCol: "release_date", TagTable: "threed_tags", TagFK: "threed_id", TagType: "threed", CacheResource: cache.ResourceThreed, Quality: video},
	{Type: mediatype.Clip, Table: "clip", TitleCol: "title", InHistory: true, CoverCol: "cover_url", DescCol: "description", DateCol: "release_date", TagTable: "clip_tags", TagFK: "clip_id", TagType: "clip", CacheResource: cache.ResourceClip, Quality: video},
	// 音乐专辑在 music_album (旧表 albums 已不存在, 查它会让总览 / 最近入库整个失败); 没有查询缓存, CacheResource 留空
	{Type: mediatype.Album, Table: "music_album", TitleCol: "title", InHistory: false, CoverCol: "cover_path", DescCol: "description", DateCol: "release_date"},
	// 音声没有封面、没有发行日期, media 也不缓存它的查询 (CacheResource 留空, 按类型清时拒绝)。
	// 喊麦不补标签与简介, 不算缺。
	// 一行里存着几十 KB 的音频指纹, 改任何一列都要把整行重写: 一次改太多会超过单条语句的时限
	{Type: mediatype.Voice, Table: "voice", TitleCol: "title", InHistory: true, DescCol: "description", GapExempt: "m.voice_type = 'hanmai'", TagTable: "voice_tags", TagFK: "voice_id", TagType: "voice", BulkFillLimit: 200,
		Quality: qualitySource{Kind: qualityAudio, BitrateCol: "source_bitrate_k", DurationCol: "duration_sec"}},
}

// coverExpr 取封面路径的 SQL 表达式 (媒体表别名 m); 没有封面的类型恒为空串。
func (t mediaTable) coverExpr() string {
	if t.CoverCol == "" {
		return "''"
	}
	return fmt.Sprintf("COALESCE(m.`%s`,'')", t.CoverCol)
}

// lookupMediaTable 按类型名取注册项。
//
// 这是所有拼表名 SQL 的【唯一】入口 —— 外部输入只有先在这里命中白名单,
// 其 Table/列名才会进 SQL。用户输入本身永远不进 SQL 字符串。
func lookupMediaTable(mediaType string) (mediaTable, error) {
	for _, t := range mediaTables {
		if t.Type == mediaType {
			return t, nil
		}
	}
	return mediaTable{}, fmt.Errorf("未知的媒体类型: %s", mediaType)
}
