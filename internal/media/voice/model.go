// Package voice 实现音声资源的三层架构。
//
// 资源特性: 纯音频、单集型 (BuildSingleEpisodeURL), 【没有封面】;
// 四层: 出品方 (studio) → 季 (season) → 小系列 (series) → 集 (episode_no), 每集是独立的一行。
// 小系列的身份 = (出品方, 系列名), 见 SeriesKey。
package voice

import "time"

// Voice 对应表 voice。
//
// ⚠️ 所有列都在这里声明 (TestSchemaMatchesModel 要求与 schema.sql 逐列对齐),
// 但【不是所有列都会被查出来】—— 见 repository 的 omitColumns。
type Voice struct {
	ID int64 `gorm:"column:id;primaryKey"`

	Title string `gorm:"column:title"`
	// Studio 出品方 (如「步非烟」); 不知道在库里是 NULL, 读出来是空串。
	Studio string `gorm:"column:studio"`
	// Season 出品方内的季号 (tinyint unsigned); 没有在库里是 NULL, 读出来是 0。
	Season int32  `gorm:"column:season"`
	Series string `gorm:"column:series"`
	// EpisodeNo 集号; 单作在库里是 NULL, 读出来是 0。
	EpisodeNo int32 `gorm:"column:episode_no"`
	// Author 作者 / CV。⚠️ 多人时是拼接串 (「小烟、小琳」), ⛔ 不要当列表切。
	Author string `gorm:"column:author"`

	// VoiceType 作品类型: audio_drama=剧情演绎音声 / hanmai=喊麦。
	//
	// ⭐ 它与 tags 分层: 标签说的是"讲什么", 这一列说的是"是什么"
	// (喊麦 3.8–9.3 分钟, 剧情音声 17.5–75 分钟, 两者时长完全不重叠)。
	// ⛔ 不做成标签, 也不提成独立 mediaType。
	// ⚠️ DB 上 NOT NULL DEFAULT 'audio_drama' ⇒ 存量行自动归为剧情音声。
	VoiceType string `gorm:"column:voice_type"`

	Description string `gorm:"column:description"`
	// DescriptionSource ai|manual。⚠️ manual 只表示"不是本地流程的模型生成的",
	// ⛔ 不代表人工逐字写 —— 外部 AI 生成后填入的也记 manual。不对外暴露。
	DescriptionSource string `gorm:"column:description_source"`

	Source     string `gorm:"column:source"`
	SourceCode string `gorm:"column:source_code"`
	SourceMD5  string `gorm:"column:source_md5"`
	// AudioFingerprint 查重用的 Chromaprint 原始帧, 单行约 115KB。
	// ⛔⛔ 任何查询都不得读它 (repository 统一 Omit), 否则一页 20 条就是 2MB。
	AudioFingerprint string `gorm:"column:audio_fingerprint"`

	DurationSec    int32 `gorm:"column:duration_sec"`
	SourceBitrateK int32 `gorm:"column:source_bitrate_k"`

	// 单集型 URL 拼接源 (内部用, 不暴露)。
	MediaFolder string `gorm:"column:media_folder"`
	MediaFormat string `gorm:"column:media_format"`

	// PlayCount / FavoriteCount 目前没有任何写入方, 恒 0 —— 不对外暴露。
	PlayCount     int64 `gorm:"column:play_count"`
	FavoriteCount int64 `gorm:"column:favorite_count"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 显式指定 DB 表名。
func (Voice) TableName() string { return "voice" }

type OrderField string

// OrderByCreatedAt 最新入库。实际排序带第二键 id DESC (shared.StableOrder)。
const OrderByCreatedAt OrderField = "created_at"
