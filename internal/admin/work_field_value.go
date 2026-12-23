package admin

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 字段的值怎么整理、怎么校验、写进哪几列。接口里的值一律是文字, 空串 = 没填。

const (
	dayDateLayout   = "2006-01-02"
	monthDateLayout = "2006-01"
	yearDateLayout  = "2006"
	minWorkYear     = 1900
	maxWorkYear     = 2100
)

// partialDateExpr 专辑的发行日期可能只知道到年或到月 (date_precision), 不补成 1 月 1 日。
const partialDateExpr = "CASE m.date_precision WHEN 'year' THEN DATE_FORMAT(m.release_date,'%Y')" +
	" WHEN 'month' THEN DATE_FORMAT(m.release_date,'%Y-%m') ELSE DATE_FORMAT(m.release_date,'%Y-%m-%d') END"

// columnValue 写进一列的值; nil = NULL。
type columnValue struct {
	Column string
	Value  any
}

// normalize 整理成存进库里的写法并校验; 写错了报 invalidQueryError, 文案点名是哪个字段。
func (f workField) normalize(raw string) (string, error) {
	value, err := f.tidy(raw)
	if err != nil {
		return "", err
	}
	if value == "" {
		if f.Required {
			return "", f.invalid("不能空着")
		}
		return "", nil
	}
	if n := utf8.RuneCountInString(value); f.MaxLength > 0 && n > f.MaxLength {
		return "", f.invalid(fmt.Sprintf("最多 %d 个字，现在是 %d 个", f.MaxLength, n))
	}
	if f.Check != nil {
		if err := f.Check(value); err != nil {
			return "", f.invalid(err.Error())
		}
	}
	return value, nil
}

func (f workField) invalid(why string) error { return invalidQueryError(f.Label + why) }

// tidy 去掉首尾空白并按种类整理; 只管写法对不对。
func (f workField) tidy(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if f.Kind == kindLongText {
		value = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(value)
	}
	if strings.ContainsFunc(value, func(r rune) bool { return isForbidden(r, f.Kind == kindLongText) }) {
		if f.Kind != kindLongText && strings.ContainsAny(value, "\r\n\u2028\u2029") {
			return "", f.invalid("不能换行")
		}
		return "", f.invalid("里有看不见的控制字符")
	}
	if value == "" {
		return "", nil
	}
	switch f.Kind {
	case kindNames:
		return strings.Join(splitNames(value), ","), nil
	case kindDate:
		return f.tidyDate(value, dayDateLayout)
	case kindPartialDate:
		return f.tidyDate(value, dayDateLayout, monthDateLayout, yearDateLayout)
	case kindNumber:
		return f.tidyNumber(value)
	case kindOption:
		return value, f.checkOptions(value)
	case kindOptionList:
		values := splitNames(value)
		return strings.Join(values, ","), f.checkOptions(values...)
	}
	return value, nil
}

// isForbidden 存进去也看不见、还会弄坏显示的字符。长文可以换行与制表。
func isForbidden(r rune, multiline bool) bool {
	if multiline && (r == '\n' || r == '\t') {
		return false
	}
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
}

// splitNames 按逗号拆开 (中文逗号、顿号也算), 各去首尾空白, 空的与重复的去掉, 次序不变。
func splitNames(value string) []string {
	var out []string
	for _, name := range strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune(",，、", r) }) {
		if name = strings.TrimSpace(name); name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func (f workField) tidyDate(value string, layouts ...string) (string, error) {
	for _, layout := range layouts {
		at, err := time.Parse(layout, value)
		if err != nil {
			continue
		}
		if at.Year() < minWorkYear || at.Year() > maxWorkYear {
			return "", f.invalid(fmt.Sprintf("的年份应在 %d 到 %d 之间", minWorkYear, maxWorkYear))
		}
		return at.Format(layout), nil
	}
	return "", f.invalid("不是一个真实的日期: " + value)
}

func (f workField) tidyNumber(value string) (string, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > f.MaxNumber {
		return "", f.invalid(fmt.Sprintf("应是 1 到 %d 的整数", f.MaxNumber))
	}
	return strconv.Itoa(n), nil
}

func (f workField) checkOptions(values ...string) error {
	for _, value := range values {
		if !slices.ContainsFunc(f.Options, func(o fieldOption) bool { return o.Value == value }) {
			return f.invalid("没有这个选项: " + value)
		}
	}
	return nil
}

var seasonPattern = regexp.MustCompile(`^(19|20)\d{2}[冬春夏秋]$`)

// checkSeason 主站按「年 + 冬春夏秋」解析季度, 别的写法不会出现在季度清单里。
func checkSeason(value string) error {
	if !seasonPattern.MatchString(value) {
		return fmt.Errorf("要写成 2026春 这样 (冬 / 春 / 夏 / 秋)")
	}
	return nil
}

// columns 这个值写进哪几列。value 是 normalize 过的。
func (f workField) columns(value string) []columnValue {
	if f.Kind == kindPartialDate {
		return f.Written(value)
	}
	out := []columnValue{{Column: f.Key, Value: nullable(value)}}
	if f.Written != nil {
		out = append(out, f.Written(value)...)
	}
	return out
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// datePrecisionColumn 日期只到年或月时补成那一段的第一天, 另记精度; 没填时精度回到列的默认值。
func datePrecisionColumn(value string) []columnValue {
	first, precision := value, "day"
	switch len(value) {
	case len(yearDateLayout):
		first, precision = value+"-01-01", "year"
	case len(monthDateLayout):
		first, precision = value+"-01", "month"
	}
	return []columnValue{{Column: "release_date", Value: nullable(first)}, {Column: "date_precision", Value: precision}}
}

// descriptionSourceColumn 在后台改过的音声简介就是人写的; 清空后没有来源可言。
func descriptionSourceColumn(value string) []columnValue {
	if value == "" {
		return []columnValue{{Column: "description_source"}}
	}
	return []columnValue{{Column: "description_source", Value: "manual"}}
}
