package favorite

import (
	"time"

	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
)

// Rating 对应 DB 表 ratings: 某用户对某部作品的 1–5 星 (同一用户同一作品一行, 改分 = 覆盖)。
type Rating struct {
	UserID    binuuid.ID `gorm:"column:user_id;primaryKey"`
	MediaType string     `gorm:"column:media_type;primaryKey"`
	MediaID   int64      `gorm:"column:media_id;primaryKey"`
	Stars     int32      `gorm:"column:stars"`
	// 两个时间由 DB 维护 (DEFAULT / ON UPDATE CURRENT_TIMESTAMP), GORM 只读不写: 时刻只有 DB 一个来源。
	// 改分时 UpsertRating 只更新 stars 列, updated_at 由 ON UPDATE 前进; 同一分数重复设行不变, 它也不动。
	CreatedAt time.Time `gorm:"column:created_at;<-:false"`
	UpdatedAt time.Time `gorm:"column:updated_at;<-:false"`
}

// TableName 显式指定 DB 表名。
func (Rating) TableName() string { return "ratings" }

// 评分的取值范围 (整数星数)。
const (
	MinStars = 1
	MaxStars = 5
)

// recommendMinStars 打分低于这个星数 (1–2 星) 的作品不再被推荐。
//
// ⭐ 全仓只有这一处: 经 RatingLevels → proto RatingLevel.not_recommended 下发,
// library 的推荐规则 (随机顺序、今天的一批、随机栏目) 与网关作品页的星级说明读的是同一份。
// ⛔ 别处不写这个数, 也不写「< 3」这样的比较。
const recommendMinStars = 3

// RatingLevel 评分的一档: 星数 + 打了这一档的作品还推不推荐。
type RatingLevel struct {
	Stars          int32
	NotRecommended bool
}

// RatingLevels 全部档位, 星数从低到高 (MinStars–MaxStars)。
func RatingLevels() []RatingLevel {
	out := make([]RatingLevel, 0, MaxStars-MinStars+1)
	for s := int32(MinStars); s <= MaxStars; s++ {
		out = append(out, RatingLevel{Stars: s, NotRecommended: s < recommendMinStars})
	}
	return out
}

// rateableTypes 能打分的类型 —— ⭐ 全仓只有这一处。
//
// 网关的作品页 myState.canRate、客户端显不显示评分控件都经 CheckRatings 的 rateable 取自这里,
// ⛔ 不在别处另写类型清单。开放新类型只改这张表。
//
// 只开放 voice: 电影 / 剧集 / 动画在卡片与「评分最高」里用的是外部评分 (TMDb 等),
// 同一页再出一个「我的评分」容易与它混淆。
//
//mediatype:overrides -- 没写的类型不能打分
var rateableTypes = map[string]bool{
	mediatype.Voice: true,
}

// IsRateable 报告某类型能否打分。白名单外的类型 (含 album / song 等本服务不存的) 一律不能。
func IsRateable(mt string) bool { return rateableTypes[mt] }
