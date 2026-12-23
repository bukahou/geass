package config

import (
	"encoding/json"
	"strings"
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// 普通接口的默认上限容得下最长的正常请求: 每一项都填到契约上限的组合筛选, 文字按 JSON 里最占地方的写法算 (\uXXXX)。
func TestMaxRequestBody_容得下填满的组合筛选(t *testing.T) {
	setSwitches(t)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("字", 200)
	type facet struct {
		Field string `json:"field"`
		Value string `json:"value"`
	}
	filled := map[string]any{"q": text, "cursor": strings.Repeat("a", 512), "limit": 50, "sort": "released", "completed": true}
	facets := make([]facet, 8)
	for i := range facets {
		facets[i] = facet{Field: string(api.FacetFieldActress), Value: text}
	}
	filled["facets"] = facets
	filled["tagIds"], filled["years"], filled["decades"] = numbers(20), numbers(50), numbers(20)
	body, err := json.Marshal(filled)
	if err != nil {
		t.Fatal(err)
	}
	if longest := int64(len(strings.ReplaceAll(string(body), "字", `\u5b57`))); longest > cfg.MaxRequestBody {
		t.Errorf("填满的组合筛选有 %d 字节, 超过普通接口的上限 %d", longest, cfg.MaxRequestBody)
	}
	if cfg.MaxAdminRequestBody <= cfg.MaxRequestBody {
		t.Errorf("后台的上限 %d 应比普通接口的 %d 大", cfg.MaxAdminRequestBody, cfg.MaxRequestBody)
	}
}

func numbers(n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = 1_000_000_000 + int64(i)
	}
	return out
}
