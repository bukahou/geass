package admin

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bukahou/geass/internal/mediatype"
)

// 每一类作品能在后台改的字段 —— 只在这里定: 表单、校验、读写、侧板「资料」里的叫法都从这里取。
// 不在这里的列一律改不了。刻意不放的:
//   - 入库时用来认作品的列 (番号、存放位置、外部编号、原始文件的 md5): 改了, 下一次入库会当成另一部
//   - 封面、集数、时长: 它们跟着文件走, 由入库脚本写
//
// 列名、长度、能不能空、枚举值照 information_schema 写, 落库测试逐列核对。

// fieldKind 一个字段怎么填。
type fieldKind string

const (
	kindText        fieldKind = "text"         // 单行文字
	kindLongText    fieldKind = "long_text"    // 可以换行
	kindNames       fieldKind = "names"        // 几个名字, 英文逗号隔开
	kindDate        fieldKind = "date"         // 2024-05-01
	kindPartialDate fieldKind = "partial_date" // 2024 / 2024-05 / 2024-05-01
	kindNumber      fieldKind = "number"       // 整数, 从 1 起
	kindOption      fieldKind = "option"       // 选一个
	kindOptionList  fieldKind = "option_list"  // 选几个, 次序有意义
)

// textColumnLength TEXT 列按字节算 65535, 一个字最多 4 字节。
const textColumnLength = 65535 / 4

// fieldOption 一个选项: 库里存的值与叫法。
type fieldOption struct{ Value, Label string }

// workField 一个可以改的字段。
type workField struct {
	Key      string // 列名, 也是接口里的字段名
	Label    string
	Kind     fieldKind
	Required bool // 不能清空
	// MaxLength 文字最多几个字 (= 列宽); MaxNumber 数字的上限
	MaxLength int
	MaxNumber int
	Options   []fieldOption
	// Suggest 表单上列出片库里已经在用的值
	Suggest bool
	Hint    string
	// Wide 值通常较长, 表单里占一整行
	Wide bool
	// OneByOne 每部都不一样 (标题、长文), 不能批量填
	OneByOne bool
	// Taken 这一列有唯一键: 撞上时怎么说
	Taken string
	// Check 除了种类自带的规则, 这个字段另有的写法要求; 参数是整理过的非空值
	Check func(value string) error
	// Written 除了这一列本身, 还要一起写的列
	Written func(value string) []columnValue
}

func textField(key, label string, maxLength int) workField {
	return workField{Key: key, Label: label, Kind: kindText, MaxLength: maxLength}
}

// titleField 作品的主标题。列可空的类型 (AV) 也不许清空: 主站拿它当卡片标题。
func titleField(key, label string, maxLength int) workField {
	return workField{Key: key, Label: label, Kind: kindText, MaxLength: maxLength, Required: true, Wide: true, OneByOne: true}
}

func otherTitleField(key, label string, maxLength int) workField {
	return workField{Key: key, Label: label, Kind: kindText, MaxLength: maxLength, Wide: true, OneByOne: true}
}

func descriptionField() workField {
	return workField{Key: "description", Label: "简介", Kind: kindLongText, MaxLength: textColumnLength, Wide: true, OneByOne: true}
}

func namesField(key, label string, maxLength int) workField {
	return workField{Key: key, Label: label, Kind: kindNames, MaxLength: maxLength, Hint: "几个人用逗号隔开"}
}

func dateField(key, label string) workField {
	return workField{Key: key, Label: label, Kind: kindDate}
}

func numberField(key, label string, maxNumber int) workField {
	return workField{Key: key, Label: label, Kind: kindNumber, MaxNumber: maxNumber}
}

func optionField(key, label string, options []fieldOption) workField {
	return workField{Key: key, Label: label, Kind: kindOption, Options: options}
}

func (f workField) required() workField { f.Required = true; return f }
func (f workField) wide() workField     { f.Wide = true; return f }
func (f workField) suggest() workField  { f.Suggest = true; return f }

func (f workField) unique(taken string) workField { f.Taken = taken; return f }

func (f workField) alsoWrites(columns func(value string) []columnValue) workField {
	f.Written = columns
	return f
}

// workEditRule 一类作品怎么改。
type workEditRule struct {
	Fields []workField
	// Locked 表单底部的一句: 哪些不能在这里改, 为什么
	Locked string
}

func lockedBy(what string) string {
	return what + "不能在这里改：入库脚本靠它认出这部作品，改了会重复入库。"
}

var (
	animeTypeOptions = []fieldOption{{"TV", "TV"}, {"Movie", "剧场版"}, {"OVA", "OVA"}, {"ONA", "ONA"}, {"Special", "特别篇"}}
	dramaTypeOptions = []fieldOption{{"TV", "电视剧"}, {"Web", "网络剧"}, {"Movie", "电视电影"}}
	albumTypeOptions = []fieldOption{{"album", "专辑"}, {"ep", "EP"}, {"single", "单曲"}, {"compilation", "合辑"}, {"soundtrack", "原声"}, {"other", "其他"}}
	voiceTypeOptions = []fieldOption{{"audio_drama", "音声剧"}, {"hanmai", "喊麦"}}
)

//mediatype:except song -- 歌曲是专辑里的一首, 后台不单独列
var workEditRules = map[string]workEditRule{
	mediatype.Anime: {
		Locked: lockedBy("存放位置"),
		Fields: []workField{
			titleField("title_cn", "中文名", 255), otherTitleField("title_jp", "日文名", 255), otherTitleField("title_en", "英文名", 255),
			descriptionField(), optionField("anime_type", "形式", animeTypeOptions),
			textField("studio", "制作公司", 255).suggest(), textField("director", "导演", 255).suggest(), dateField("release_date", "首播"),
			{Key: "season", Label: "季度", Kind: kindText, MaxLength: 20, Suggest: true, Hint: "写成 2026春", Check: checkSeason},
		},
	},
	mediatype.Movie: {
		Locked: lockedBy("TMDb 编号"),
		Fields: []workField{
			titleField("title_cn", "中文名", 255).unique("已经有同名的电影"), otherTitleField("title_original", "原名", 255), descriptionField(),
			textField("tagline", "宣传语", 255).wide(),
			namesField("director", "导演", 255), namesField("writers", "编剧", 255), namesField("actors", "演员", 500).wide(),
			{Key: "country", Label: "国家 / 地区", Kind: kindOptionList, MaxLength: 64, Options: regionOptions, Wide: true},
			optionField("language", "语言", languageOptions), dateField("release_date", "上映"),
		},
	},
	mediatype.Drama: {
		Locked: lockedBy("TMDb 编号"),
		Fields: []workField{
			titleField("title_cn", "中文名", 255), otherTitleField("title_original", "原名", 255), descriptionField(),
			optionField("drama_type", "分类", dramaTypeOptions), namesField("director", "导演", 255), namesField("actors", "演员", 500).wide(),
			optionField("country", "国家 / 地区", regionOptions), dateField("release_date", "首播"), dateField("end_date", "完结"),
		},
	},
	mediatype.Album: {
		Locked: "歌手和曲目不能在这里改，它们连着歌曲表。",
		Fields: []workField{
			titleField("title", "专辑名", 255), descriptionField(), optionField("album_type", "形式", albumTypeOptions).required(),
			textField("category", "分类", 100).suggest(),
			{Key: "release_date", Label: "发行", Kind: kindPartialDate, Hint: "只知道年或月时写 2019 或 2019-05", Written: datePrecisionColumn},
		},
	},
	mediatype.AV: {
		Locked: lockedBy("番号"),
		Fields: []workField{
			titleField("title", "标题", 500), otherTitleField("title_en", "英文标题", 500), namesField("actress", "演员", 500).required().wide(),
			textField("maker", "片商", 100).suggest(), textField("label", "厂牌", 100).suggest(), textField("series", "系列", 255).suggest(),
			textField("director", "导演", 255).suggest(), dateField("release_date", "发行"),
		},
	},
	mediatype.UraAnime: {
		Locked: lockedBy("FANZA 编号"),
		Fields: []workField{
			titleField("title_jp", "标题", 255), descriptionField(), textField("maker", "制作", 100).suggest(), textField("label", "厂牌", 100).suggest(),
			textField("series", "系列", 255).suggest(), numberField("volume", "第几卷", 9999), dateField("release_date", "发行"),
		},
	},
	mediatype.Threed: {
		Locked: lockedBy("存放位置"),
		Fields: []workField{
			titleField("title", "标题", 500), descriptionField(), textField("studio", "社团", 255).suggest(), textField("series", "系列", 255).suggest(),
			numberField("volume", "第几卷", 9999), dateField("release_date", "发行"),
		},
	},
	mediatype.Clip: {
		Locked: lockedBy("存放位置"),
		Fields: []workField{
			titleField("title", "标题", 500), descriptionField(), textField("maker", "出品", 255).suggest(), namesField("actors", "演员", 500).wide(),
			dateField("release_date", "发行"),
		},
	},
	mediatype.Voice: {
		Locked: lockedBy("存放位置"),
		Fields: []workField{
			titleField("title", "标题", 255), descriptionField().alsoWrites(descriptionSourceColumn), textField("studio", "出品方", 64).suggest(),
			numberField("season", "第几季", 255), textField("series", "系列", 255).suggest(), numberField("episode_no", "第几集", 99999),
			textField("author", "作者", 100).suggest(), optionField("voice_type", "形式", voiceTypeOptions).required(),
		},
	},
}

func (t mediaTable) editRule() workEditRule { return workEditRules[t.Type] }

// field 按名字找这一类可以改的字段。
func (t mediaTable) field(key string) (workField, bool) {
	fields := t.editRule().Fields
	i := slices.IndexFunc(fields, func(f workField) bool { return f.Key == key })
	if i < 0 {
		return workField{}, false
	}
	return fields[i], true
}

// readExpr 把现在的值取成文字的 SQL 表达式 (媒体表别名 m), 写法与接口里的相同; 没填 (NULL 或空串) 是空串。
func (f workField) readExpr() string {
	col := "m.`" + f.Key + "`"
	switch f.Kind {
	case kindDate:
		col = "DATE_FORMAT(" + col + ",'%Y-%m-%d')"
	case kindPartialDate:
		col = partialDateExpr
	case kindNumber:
		col = "CAST(" + col + " AS CHAR)"
	}
	return "COALESCE(" + col + ",'')"
}

// display 值的叫法: 选项换成中文, 几个的用顿号隔开; 不在选项里的原样给。
func (f workField) display(value string) string {
	if value == "" {
		return ""
	}
	switch f.Kind {
	case kindOption:
		return f.optionLabel(value)
	case kindOptionList:
		var labels []string
		for _, v := range splitNames(value) {
			labels = append(labels, f.optionLabel(v))
		}
		return strings.Join(labels, "、")
	}
	return value
}

func (f workField) optionLabel(value string) string {
	for _, o := range f.Options {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

// fieldFact 侧板「资料」里与可改字段对应的一行: 叫法、读法、选项的中文都用字段清单里的。清单里没有这个字段时启动即失败。
func fieldFact(mediaType, key string) workFact {
	for _, f := range workEditRules[mediaType].Fields {
		if f.Key == key {
			return workFact{Label: f.Label, Expr: f.readExpr(), Display: f.display}
		}
	}
	panic(fmt.Sprintf("%s 没有可以改的字段 %s", mediaType, key))
}
