package admin

import "fmt"

// metadataField 会统计缺口的资料字段。
type metadataField string

const (
	fieldTags        metadataField = "tags"
	fieldDescription metadataField = "description"
	fieldReleaseDate metadataField = "release_date"
	fieldCover       metadataField = "cover"
)

// metadataFields 的顺序即展示顺序。
var metadataFields = []metadataField{fieldTags, fieldDescription, fieldReleaseDate, fieldCover}

// missingCondition 「这部作品缺这一项资料」的 SQL 条件 (媒体表别名 m)。
//
// 哪些算缺只在这里和注册表里定: 计数、按缺口筛作品都用它, ⛔ 不在别处另写一份。
//   - 表里没有这一列 / 没有标签表的类型不统计这一项 (AV 没有简介, 音乐没有标签, 音声没有封面与发行日期) → ok = false
//   - 注册表标了 GapExempt 的作品不算缺 (喊麦)
//   - 空串与 NULL 都算缺
func missingCondition(t mediaTable, field metadataField) (cond string, ok bool) {
	switch field {
	case fieldTags:
		if t.TagTable == "" {
			return "", false
		}
		cond = fmt.Sprintf("NOT EXISTS (SELECT 1 FROM `%s` gap_tag WHERE gap_tag.`%s` = m.id)", t.TagTable, t.TagFK)
	case fieldDescription:
		if t.DescCol == "" {
			return "", false
		}
		cond = fmt.Sprintf("COALESCE(m.`%s`,'') = ''", t.DescCol)
	case fieldReleaseDate:
		if t.DateCol == "" {
			return "", false
		}
		cond = fmt.Sprintf("m.`%s` IS NULL", t.DateCol)
	case fieldCover:
		if t.CoverCol == "" {
			return "", false
		}
		cond = fmt.Sprintf("COALESCE(m.`%s`,'') = ''", t.CoverCol)
	default:
		return "", false
	}
	if t.GapExempt != "" {
		cond = fmt.Sprintf("(%s AND NOT (%s))", cond, t.GapExempt)
	}
	return cond, true
}
