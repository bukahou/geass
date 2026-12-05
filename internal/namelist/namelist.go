// Package namelist 拆多人拼接串 —— av 的主演 (「鷲尾めい, 凪ひかる」)、clip 的出演、voice 的作者 (「小烟、小琳」)。
//
// 卡片上的主演 (internal/cardmeta) 与 media 模块的计数、维度页 (internal/media/shared) 都按这里拆:
// 两处各拆一遍时, 卡片上的人数与点进去的部数迟早对不上。
package namelist

import "strings"

// 各列的分隔符。
const (
	// Comma av.actress / clip.actors 的分隔符 (逗号后可能带空格, 拆完去两侧空白)。
	Comma = ","
	// IdeographicComma voice.author 的分隔符 (中文顿号)。
	IdeographicComma = "、"
)

// Split 按 sep 拆开: 去两侧空白, 丢掉空段, 同一个名字只留第一次 (顺序即原顺序)。
// 没有任何名字时返回 nil。
//
// ⚠️ 去重是必要的: 一部作品不能给同一人记两部 (实测有「佐山愛, 佐山愛」这样的写法)。
func Split(raw, sep string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, sep) {
		name := strings.TrimSpace(part)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}
