package admin

import (
	"fmt"
	"strconv"
	"strings"
)

// WorkFilter 作品页的筛选条件, 同时满足才算。零值 = 不筛。
type WorkFilter struct {
	// Missing 缺这一项资料; MissingAny = 缺任意一项
	Missing    metadataField
	MissingAny bool
	// Watched 有没有人看过; nil = 不限
	Watched *bool
	TagID   int64
	Keyword string
	// Only 只取这几部 (类型 → 编号); 没点到的类型一部都不列。nil = 不限
	Only map[string][]int64
}

// sqlCondition 一段条件与它的参数。用户输入只会出现在 args 里。
type sqlCondition struct {
	sql  string
	args []any
}

// likeEscaper 转义 LIKE 的通配符与转义符: 输入里的 % _ \ 按字面匹配 (与 media 的 shared.LikeContains 同一规则, 服务之间不互相 import)。
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// watchedCondition 「有人看过」的 SQL 条件 (媒体表别名 m)。与片库表的「看过」同一口径: 有播放历史。
func watchedCondition(t mediaTable) string {
	return fmt.Sprintf("EXISTS (SELECT 1 FROM history seen WHERE seen.media_type = '%s' AND seen.media_id = m.id)", t.Type)
}

// condition 这一类里符合筛选的条件; ok = false 表示这一类不可能有符合的 (没有这一项资料 / 不记播放历史 / 没有标签)。
func (f WorkFilter) condition(t mediaTable) (cond sqlCondition, ok bool) {
	var parts []string
	add := func(sql string, args ...any) {
		parts = append(parts, sql)
		cond.args = append(cond.args, args...)
	}
	if f.Only != nil {
		ids := f.Only[t.Type]
		if len(ids) == 0 {
			return sqlCondition{}, false
		}
		add("m.id IN ?", ids)
	}
	if f.Missing != "" {
		missing, ok := missingCondition(t, f.Missing)
		if !ok {
			return sqlCondition{}, false
		}
		add(missing)
	}
	if f.MissingAny {
		var any []string
		for _, field := range metadataFields {
			if missing, ok := missingCondition(t, field); ok {
				any = append(any, missing)
			}
		}
		if len(any) == 0 {
			return sqlCondition{}, false
		}
		add("(" + strings.Join(any, " OR ") + ")")
	}
	if f.Watched != nil {
		if !t.InHistory {
			return sqlCondition{}, false
		}
		if *f.Watched {
			add(watchedCondition(t))
		} else {
			add("NOT " + watchedCondition(t))
		}
	}
	if f.TagID != 0 {
		if t.TagTable == "" {
			return sqlCondition{}, false
		}
		add(fmt.Sprintf("EXISTS (SELECT 1 FROM `%s` tagged WHERE tagged.`%s` = m.id AND tagged.tag_id = ?)", t.TagTable, t.TagFK), f.TagID)
	}
	if f.Keyword != "" {
		c := keywordCondition(t, f.Keyword)
		add(c.sql, c.args...)
	}
	if len(parts) == 0 {
		return sqlCondition{sql: "TRUE"}, true
	}
	cond.sql = strings.Join(parts, " AND ")
	return cond, true
}

// keywordCondition 标题、别名、人名公司名、系列、番号里任一列包含关键词; 纯数字 (可带 #) 时编号相等也算。
func keywordCondition(t mediaTable, keyword string) sqlCondition {
	pattern := "%" + likeEscaper.Replace(keyword) + "%"
	p := t.profile()
	var (
		parts []string
		args  []any
	)
	for _, col := range append([]string{t.TitleCol}, p.Search...) {
		parts = append(parts, ciText("m.`"+col+"`")+" LIKE ?")
		args = append(args, pattern)
	}
	if p.SearchExtra != "" {
		parts = append(parts, p.SearchExtra)
		args = append(args, pattern)
	}
	if id, err := strconv.ParseInt(strings.TrimPrefix(keyword, "#"), 10, 64); err == nil && id > 0 {
		parts = append(parts, "m.id = ?")
		args = append(args, id)
	}
	return sqlCondition{sql: "(" + strings.Join(parts, " OR ") + ")", args: args}
}
