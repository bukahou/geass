// Package uraanime 实现里番资源的三层架构。
//
// 业务名: lifan (转码脚本/HDD 目录), uraanime (Go 包), ura_anime (DB 表)。
// 资源特性: 单集型 (跟 av 同, 用 BuildSingleEpisodeURL), 但有 series 字段。
package uraanime

import "time"

// UraAnime 对应表 geass_v2.ura_anime, 里番作品元数据。
//
// 跟 av 的差异:
//   - 无 code (番号) / actress / maker 字段
//   - 有 series (所属系列) / maker (发行商) / label (厂牌) 字段, ⛔ 无 episodes
//   - 虽有 episodes 字段, 但 process-lifan.sh 仍是 single 模式 (URL 1 个)
type UraAnime struct {
	ID int64 `gorm:"column:id;primaryKey"`

	// 日文标题 (必填, 里番一般以日文为正名)。
	TitleJP string `gorm:"column:title_jp"`

	Description string `gorm:"column:description"`
	CoverURL    string `gorm:"column:cover_url"`

	// 单集型 URL 拼接源 (内部用, 不暴露)。
	MediaFolder string `gorm:"column:media_folder"`
	MediaFormat string `gorm:"column:media_format"`

	// Series 是所属系列 (例: "茜ハ摘マレ染メラレル"), 同系列作品聚合用。
	Series string `gorm:"column:series"`

	// Maker 是发行商 (FANZA 的「メーカー」), 2026-09-12 由 Studio 改名而来。
	//
	// ⚠️ 它一直装的就是发行商, 只是列名叫 studio —— 那是个错名, 不是换了含义。
	// 重建数据源(FANZA)时对齐 av 表纠正了。
	Maker string `gorm:"column:maker"`

	ReleaseDate time.Time `gorm:"column:release_date"`

	Duration int32 `gorm:"column:duration"`

	// Resolution 源画质 480p/720p/1080p/2160p, 按源片宽度归档 (≥3840/≥1920/≥1280/其余)。
	// ⚠️ 这里是 ffprobe【实测】值; movie.resolution 同名但是人工默认填的 1080p, 口径不同。
	// 2026-09-13 新增, 暂未对外暴露。
	Resolution string `gorm:"column:resolution"`

	// SourceBitrateK 源视频码率 (kbps, ffprobe 实测)。暂未对外暴露。
	SourceBitrateK int32 `gorm:"column:source_bitrate_k"`

	ViewCount     int64 `gorm:"column:view_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`

	// ===== 2026-09-12 重建时新增。⚠️ 目前【只在 model 层声明, 不对外暴露】=====
	//
	// 声明它们不是为了现在用, 是因为 TestSchemaMatchesModel 要求 model 与
	// schema.sql 逐列对齐 —— 而那条约束正是本次故障的防线:
	// ⛔ 少一列 → 字段静默消失; ⛔ 多一列 → GORM 运行时 Unknown column。
	// (本次 studio 被删而 model 没跟上, 症状就是后者: listAndCount 用 Omit 会显式
	//  枚举列, 于是 SELECT 里带上了一个不存在的列 → 1054 → 里番整块不可用。)

	// DMMCid 是 FANZA 的 cid, 【外部主键】—— 有它才能校验 / 去重 / 重抓。
	// ⚠️ source=manual 的行没有 cid (UNIQUE 允许多个 NULL)。
	DMMCid string `gorm:"column:dmm_cid"`

	// Label 是 FANZA 的レーベル (厂牌), 与 Maker (メーカー, 发行商) 是两个维度。
	// ⛔ 暂未做成筛选维度: FacetField 是 @frozen 枚举且无 unknown 兜底,
	// 加新值会让【老客户端整个响应解码失败】⇒ 必须先发客户端再上后端。
	Label string `gorm:"column:label"`

	// Source 数据来源: fanza | fanza_oldsite | manual。
	Source string `gorm:"column:source"`

	// Volume 卷号 (第N巻 / ＃N / 前編=1 後編=2)。
	// ⛔⛔ 它【不是集数】—— 序号与总数连量纲都不是一个。谁想把它映进
	// MediaCard.TotalEpisodes 先看 gateway/v2/shared/card.go 里那段注释。
	Volume int32 `gorm:"column:volume"`

	// StillsCount 剧照数。⚠️ 已有真值(3097 张/178 部)但后端尚无 stills 支持,
	// 要做的话照 av 的 BuildStillURLs(folder, "stills/jp-%d.jpg", count) 搬。
	StillsCount int32 `gorm:"column:stills_count"`

	// BackdropURL 第一张剧照的完整 URL (卡片的横版图), service 拼好; 不是表里的列。
	BackdropURL string `gorm:"-"`

	DMMMakerID  string `gorm:"column:dmm_maker_id"`
	DMMLabelID  string `gorm:"column:dmm_label_id"`
	DMMSeriesID string `gorm:"column:dmm_series_id"`
}

// TableName 显式指定 DB 表名 (注意 Go 包名 uraanime, DB 表名 ura_anime)。
func (UraAnime) TableName() string { return "ura_anime" }

type OrderField string

const (
	OrderByFavoriteCount OrderField = "favorite_count"
	OrderByViewCount     OrderField = "view_count"
	OrderByReleaseDate   OrderField = "release_date"
	// OrderByCreatedAt 最新入库 —— ⛔ 不是 release_date (那是"最新发布")。
	// ⚠️ 实际排序带第二键 id DESC, 见 repository 的 stableOrder。
	OrderByCreatedAt OrderField = "created_at"
)
