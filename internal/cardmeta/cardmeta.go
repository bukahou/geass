// Package cardmeta 决定各类型媒体卡片的【副标题字段】—— 发行日、入库时刻、评分、总集数、是否完结、片长,
// 私密类型的番号、片名、主演 / 出演、厂牌、卷号、系列, 以及音声的作者、集号、季、作品类型与简介:
// 哪个类型给哪几项、各取自完整对象的哪一列、单位怎么换。
//
// 网关的浏览卡片 (gateway/v2/shared 的 CardFromXxx) 与个人层服务的作品补全
// (mediaclient → history / favorite 的 MediaInfo → 「我的」里的卡) 都从这里取。
// 两处各写一份时, 同一部作品在浏览与收藏里会出现两种副标题。
//
// 约定: 数值零值 = 没有 (网关映射时省略); IsCompleted 为 nil = 该类型不给这项 ——
// 它是唯一用 nil 区分的, 因为 false (连载中) 本身是有意义的值。
// 年份与日期的格式 (按站点时区取) 不在这里, 在网关; 这里只给原始的发行日时刻。
package cardmeta

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/internal/namelist"
)

// Meta 是一张卡片的副标题字段。
type Meta struct {
	// ReleaseDate 发行日的时刻; nil = 没有。
	ReleaseDate *timestamppb.Timestamp
	// AddedAt 入库时刻 (下游的 created_at, media 已换算成正确的时刻); nil = 没有或该类型不给 (七类视频与音声以外)。
	AddedAt *timestamppb.Timestamp
	// Rating 评分 0–10; 0 = 没有 (站内没有 0 分作品)。
	Rating float64
	// TotalEpisodes 总集数; 0 = 没有或该类型不给。
	TotalEpisodes int32
	// IsCompleted 作品是否完结; nil = 该类型不给。
	IsCompleted *bool
	// DurationSeconds 片长 (秒); 0 = 没有或该类型不给。
	DurationSeconds int32

	// ---- 私密类型 (空串 / 0 / nil = 没有或该类型不给) ----

	// Code av 番号。
	Code string
	// WorkTitle av 不带番号的片名 (卡片 title 仍是「番号 片名」)。
	WorkTitle string
	// Cast av 主演 / clip 出演, 按库里的顺序, 最多 CastMax 个。
	Cast []string
	// CastCount 一共几位 (可能多于 Cast 的个数)。
	CastCount int32
	// Maker av 厂牌 / uraanime 制作 / threed 工作室。
	Maker string
	// Volume uraanime / threed 的卷号。
	Volume int32
	// Series uraanime / threed / voice 的系列名 (作品页「这一系列」的标题、卡片上的系列都用它)。
	Series string

	// ---- 音声 (空串 / 0 = 没有或该类型不给) ----

	// Author 音声作者 / CV, 库里原样的拼接串 (拆开的名字在 Cast)。
	Author string
	// EpisodeNo 音声在系列里的集号; 单篇为 0。
	EpisodeNo int32
	// SeasonNo 音声在出品方内的季号。
	SeasonNo int32
	// VoiceType 音声的作品类型 (audio_drama / hanmai)。
	VoiceType string
	// Description 音声简介全文: 音声没有封面, 简介是卡片上唯一能说清"这是什么"的东西 —— 其余类型不给。
	Description string
}

// CastMax 卡片上最多列几位主演 (其余由 CastCount 体现)。
const CastMax = 3

// castOf 拆主演 / 出演 (逗号, 拆法见 namelist), 取前 CastMax 个与总人数。
func castOf(raw string) ([]string, int32) { return castOfSep(raw, namelist.Comma) }

// VoiceCast 音声的作者 (CV) 按「、」拆开, 取前 CastMax 个与总人数 —— 卡片的 cast / castCount。
//
// ⭐ 拆法与 media 的作者维度 (by-facet author、top-facets、author= 筛选) 同一份 namelist,
// 所以卡片上每个名字原样拿去作 author 的 value 都查得到。
func VoiceCast(v *voicev1.Voice) ([]string, int32) {
	if v == nil {
		return nil, 0
	}
	return castOfSep(v.GetAuthor(), namelist.IdeographicComma)
}

func castOfSep(raw, sep string) ([]string, int32) {
	names := namelist.Split(raw, sep)
	n := int32(len(names))
	if len(names) > CastMax {
		names = names[:CastMax]
	}
	return names, n
}

// Anime 动画: 发行日、评分、总集数、是否完结。
func Anime(a *animev1.Anime) Meta {
	if a == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:   a.GetReleaseDate(),
		AddedAt:       a.GetCreatedAt(),
		Rating:        a.GetRating(),
		TotalEpisodes: a.GetTotalEpisodes(),
		IsCompleted:   boolPtr(a.GetIsCompleted()),
	}
}

// Drama 剧集: 发行日、评分、总集数、是否完结。
func Drama(d *dramav1.Drama) Meta {
	if d == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:   d.GetReleaseDate(),
		AddedAt:       d.GetCreatedAt(),
		Rating:        d.GetRating(),
		TotalEpisodes: d.GetTotalEpisodes(),
		IsCompleted:   boolPtr(d.GetIsCompleted()),
	}
}

// Movie 电影: 发行日、评分、片长。
//
// ⚠️ runtime 是【分钟】(DB 与 proto 都是), 卡片的 durationSeconds 是【秒】—— 这里换算。
// 统一用秒是为了客户端不必按类型记单位。
func Movie(m *moviev1.Movie) Meta {
	if m == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:     m.GetReleaseDate(),
		AddedAt:         m.GetCreatedAt(),
		Rating:          m.GetRating(),
		DurationSeconds: m.GetRuntime() * 60,
	}
}

// AV: 发行日、片长 (duration 是分钟, 换算成秒)、番号、片名、主演、厂牌。
func AV(a *avv1.AV) Meta {
	if a == nil {
		return Meta{}
	}
	cast, n := castOf(a.GetActress())
	return Meta{
		ReleaseDate:     a.GetReleaseDate(),
		AddedAt:         a.GetCreatedAt(),
		DurationSeconds: a.GetDuration() * 60,
		Code:            a.GetCode(),
		WorkTitle:       a.GetTitle(),
		Cast:            cast,
		CastCount:       n,
		Maker:           a.GetMaker(),
	}
}

// UraAnime 里番: 发行日、片长 (duration 是分钟, 换算成秒)、制作、卷号、系列。
//
// ⛔ 不给 TotalEpisodes —— 里番表没有总集数这一列。
// ⚠️ volume 是【第几卷】, TotalEpisodes 是【共几集】, 一个序号一个总数, ⛔ 不能拿来顶替:
// 映过去界面会显示 "看到 EP 01 / 3" 而那个 3 是第三卷。省略是安全的, 客户端只在有值时显示。
func UraAnime(u *uraanimev1.UraAnime) Meta {
	if u == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:     u.GetReleaseDate(),
		AddedAt:         u.GetCreatedAt(),
		DurationSeconds: u.GetDuration() * 60,
		Maker:           u.GetMaker(),
		Volume:          u.GetVolume(),
		Series:          u.GetSeries(),
	}
}

// Threed 3D: 发行日、总集数、工作室、卷号、系列。
func Threed(t *threedv1.Threed) Meta {
	if t == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:   t.GetReleaseDate(),
		AddedAt:       t.GetCreatedAt(),
		TotalEpisodes: t.GetTotalEpisodes(),
		Maker:         t.GetStudio(),
		Volume:        t.GetVolume(),
		Series:        t.GetSeries(),
	}
}

// Clip 短剧: 发行日、总集数、出演。
func Clip(c *clipv1.Clip) Meta {
	if c == nil {
		return Meta{}
	}
	cast, n := castOf(c.GetActors())
	return Meta{
		ReleaseDate:   c.GetReleaseDate(),
		AddedAt:       c.GetCreatedAt(),
		TotalEpisodes: c.GetTotalEpisodes(),
		Cast:          cast,
		CastCount:     n,
	}
}

// Voice 音声: 入库时刻、片长 (秒)、作者 (原样 + 拆开的名字)、出品方 (maker)、季、系列、集号、作品类型、简介全文。
//
// ⛔ 不给发行日 / 评分 / 总集数: 音声没有这些数据。「第 2 集 / 共 3 集」的总数是作品页的同一系列件数, 不在卡片上。
func Voice(v *voicev1.Voice) Meta {
	if v == nil {
		return Meta{}
	}
	cast, n := VoiceCast(v)
	return Meta{
		AddedAt:         v.GetCreatedAt(),
		DurationSeconds: v.GetDurationSec(),
		Cast:            cast,
		CastCount:       n,
		Maker:           v.GetStudio(),
		Series:          v.GetSeries(),
		Author:          v.GetAuthor(),
		EpisodeNo:       v.GetEpisodeNo(),
		SeasonNo:        v.GetSeason(),
		VoiceType:       v.GetVoiceType(),
		Description:     v.GetDescription(),
	}
}

func boolPtr(v bool) *bool { return &v }
