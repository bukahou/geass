package media_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// schema_consistency_test.go —— 防"DB 加了列, 代码没跟上"的护栏。
//
// # 为什么需要它
//
// 这类缺口不会让编译失败, 也不会让任何测试变红 —— GORM 只 SELECT model 里声明的列,
// DB 多出来的列静默消失。实际发生过两次:
//   - drama 落后 9 列 + 整个 drama_episodes 子表没接, 6 周后才被发现
//   - albums 的 external_id / metadata_source 至今 74 行中 51 行有值, 代码从未读过
//
// 八个媒体资源是高度平行的实现 (api+service+repository+mapper 约 7600 行同构代码),
// 彼此之间没有任何一致性约束, 所以"某一个落后了"是不可见的。本测试补上这层约束。
//
// # 检查的是什么
//
// 每个资源的 schema.sql (手工维护, 镜像 TiDB) 与 model.go 的 gorm:"column:" tag
// 必须一一对应。表与 struct 的对应关系取自 model.go 里显式声明的 TableName()。
//
// # 检查不了什么
//
// schema.sql 是手写的, 它自己也可能落后于真实 TiDB。那一层需要连库比对,
// 属于本地/手动动作 (CI 没有 TiDB 凭证, 也不该有)。本测试保证的是:
// **一旦有人更新了 schema.sql, model 必须同步** —— 把双向漂移压缩成单向。

var (
	// 匹配 CREATE TABLE `x` ( 或 CREATE TABLE IF NOT EXISTS x (  —— 仓内两种写法都有
	reCreateTable = regexp.MustCompile("(?i)CREATE TABLE\\s+(?:IF NOT EXISTS\\s+)?`?([a-z_]+)`?\\s*\\(")
	// 列定义行, 仓内两种写法都有:
	//   `col` type ...            (drama/av/album/anime: 从 SHOW CREATE TABLE 抄来的)
	//   col          TYPE ...     (movie/threed/clip/tag: 手写的对齐风格)
	reColumnTick = regexp.MustCompile("^\\s*`([a-z0-9_]+)`\\s+[a-zA-Z]")
	reColumnBare = regexp.MustCompile(`(?i)^\s*([a-z0-9_]+)\s+(BIGINT|INT|VARCHAR|TEXT|DATE|DATETIME|TIMESTAMP|DECIMAL|TINYINT|ENUM|BOOLEAN|CHAR|FLOAT|DOUBLE|JSON|BLOB|MEDIUMTEXT|LONGTEXT)\b`)
	// model.go: func (X) TableName() string { return "tbl" }
	reTableName  = regexp.MustCompile(`func\s+\((\w+)\)\s+TableName\(\)\s+string\s*\{\s*return\s+"([a-z_]+)"`)
	reStructHead = regexp.MustCompile(`type\s+(\w+)\s+struct\s*\{`)
	reGormColumn = regexp.MustCompile(`gorm:"column:([a-z0-9_]+)([^"]*)"`)
)

// ⚠️ 类型白名单含 JSON (2026-09-16): 漏了它会让整列读不到, 反过来报成"model 多出列"。
// ⚠️ 列名正则含数字 (2026-09-14): 之前 voice.source_md5 被截成 source_md, 报了一个不存在的"多出列"。
// 关联表 (只有两个外键列) 不建 model struct, 由 repository 直接写 SQL 操作 —— 跳过。
var joinTables = map[string]bool{
	"anime_tags": true, "drama_tags": true, "av_tags": true,
	"ura_anime_tags": true, "threed_tags": true, "clip_tags": true, "movie_tags": true, "voice_tags": true,
}

func TestSchemaMatchesModel(t *testing.T) {
	schemas, err := filepath.Glob("*/schema.sql")
	if err != nil || len(schemas) == 0 {
		t.Fatalf("未找到任何 schema.sql (glob err=%v)", err)
	}

	// 表的归属: 谁的 model.go 为它声明了 TableName(), 表就归谁。
	// 需要这层是因为 schema.sql 常顺带记录共享表 —— 例如 drama/schema.sql 里也抄了
	// tags 的定义供对照, 但 tags 归 internal/media/tag 管, 不该要求 drama 有 Tag struct。
	owner := map[string]string{}
	for _, sp := range schemas {
		res := filepath.Dir(sp)
		src, err := os.ReadFile(filepath.Join(res, "model.go"))
		if err != nil {
			continue
		}
		for table := range parseModelStructs(string(src)) {
			owner[table] = res
		}
	}

	for _, schemaPath := range schemas {
		resource := filepath.Dir(schemaPath)
		t.Run(resource, func(t *testing.T) {
			modelPath := filepath.Join(resource, "model.go")
			modelSrc, err := os.ReadFile(modelPath)
			if err != nil {
				t.Skipf("%s 无 model.go, 跳过", resource)
			}
			schemaSrc, err := os.ReadFile(schemaPath)
			if err != nil {
				t.Fatal(err)
			}

			tables := parseSchemaTables(string(schemaSrc))
			structs := parseModelStructs(string(modelSrc))

			for table, schemaCols := range tables {
				if joinTables[table] {
					continue
				}
				// 别人拥有的共享表, 由其属主那一轮检查
				if o, ok := owner[table]; ok && o != resource {
					continue
				}
				modelCols, ok := structs[table]
				if !ok {
					t.Errorf("表 %s 在 %s 里有定义, 但没有任何 model.go 为它声明 TableName()\n"+
						"  → 若这是本资源的表, 加 struct 并声明 func (X) TableName() string { return %q };\n"+
						"     若它属于别的资源, 确认那边的 model.go 已声明", table, schemaPath, table)
					continue
				}
				if missing := diff(schemaCols, modelCols); len(missing) > 0 {
					t.Errorf("表 %s: model.go 缺少 %d 列 → %s\n"+
						"  → DB 加了列但 GORM model 没跟上, 这些字段会静默消失 (查询不到 / 写不进去)",
						table, len(missing), strings.Join(missing, ", "))
				}
				if extra := diff(modelCols, schemaCols); len(extra) > 0 {
					t.Errorf("表 %s: model.go 多出 %d 列 → %s\n"+
						"  → schema.sql 未声明这些列。若 DB 确实有, 补进 schema.sql; 否则 model 写错了列名 (GORM 会在运行时报 Unknown column)",
						table, len(extra), strings.Join(extra, ", "))
				}
			}
		})
	}
}

// parseSchemaTables 从 schema.sql 抽出 表名 → 列名集合。
func parseSchemaTables(src string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	lines := strings.Split(src, "\n")

	var cur string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue // 注释行: 避免把文档里举例的列名当成真列
		}
		if m := reCreateTable.FindStringSubmatch(line); m != nil {
			cur = m[1]
			out[cur] = map[string]bool{}
			continue
		}
		if cur == "" {
			continue
		}
		if strings.HasPrefix(trimmed, ")") { // 表定义结束
			cur = ""
			continue
		}
		// 索引/约束行不是列
		upper := strings.ToUpper(trimmed)
		if strings.HasPrefix(upper, "PRIMARY KEY") || strings.HasPrefix(upper, "UNIQUE KEY") ||
			strings.HasPrefix(upper, "KEY ") || strings.HasPrefix(upper, "INDEX ") ||
			strings.HasPrefix(upper, "CONSTRAINT") || strings.HasPrefix(upper, "FOREIGN KEY") {
			continue
		}
		if m := reColumnTick.FindStringSubmatch(line); m != nil {
			out[cur][m[1]] = true
		} else if m := reColumnBare.FindStringSubmatch(line); m != nil {
			out[cur][strings.ToLower(m[1])] = true
		}
	}
	return out
}

// parseModelStructs 从 model.go 抽出 表名 → 列名集合 (经 TableName() 建立映射)。
func parseModelStructs(src string) map[string]map[string]bool {
	// struct 名 → 表名
	structToTable := map[string]string{}
	for _, m := range reTableName.FindAllStringSubmatch(src, -1) {
		structToTable[m[1]] = m[2]
	}

	out := map[string]map[string]bool{}
	heads := reStructHead.FindAllStringSubmatchIndex(src, -1)
	for i, h := range heads {
		name := src[h[2]:h[3]]
		table, ok := structToTable[name]
		if !ok {
			continue // 没有 TableName() 的 struct 不是 DB model
		}
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		body := src[h[1]:end]
		if idx := strings.Index(body, "\n}"); idx >= 0 {
			body = body[:idx]
		}
		cols := map[string]bool{}
		for _, m := range reGormColumn.FindAllStringSubmatch(body, -1) {
			// ⚠️ GORM 的只读字段 (tag 含 "->") 【不是本表的列】—— 它是 JOIN 出来的派生值
			// (如 music_album.primary_artist_name 取自 music_artist.name)。
			// ⛔ 拿它跟 schema.sql 比会报一个不存在的"多出列"。
			if strings.Contains(m[2], "->") {
				continue
			}
			cols[m[1]] = true
		}
		out[table] = cols
	}
	return out
}

// diff 返回在 a 中但不在 b 中的键 (已排序, 保证报错信息稳定)。
func diff(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
