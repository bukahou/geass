package admin

import "fmt"

// mediaTable 描述一个媒体类型在 DB 里的形状。
//
// admin 直连 DB (CQRS 读侧), 各表列名差异必须集中在这一张注册表里 ——
// 散在各条 SQL 里就是七份复制。全部值 2026-08-30 用 information_schema 逐表核实,
// 不是照直觉写的。
type mediaTable struct {
	// Table 是表名。⚠️ history.media_type 的枚举值与表名不完全一致:
	// 枚举是 'album' (单数), 表是 'albums' —— 所以 Type 与 Table 分开存。
	Type  string
	Table string
	// TitleCol 是展示用主标题列 (逐表核实: anime/drama/movie=title_cn,
	// ura_anime=title_jp, av/threed/clip/albums=title)。
	TitleCol string
	// HasViewCount: albums 没有 view_count 列, SUM 它会直接 SQL 报错。
	HasViewCount bool
	// TagTable / TagFK: 标签关联表与其外键列; albums 无标签表, 两者为空。
	TagTable string
	TagFK    string
}

// mediaTables 的顺序即 Dashboard 展示顺序。
var mediaTables = []mediaTable{
	{Type: "anime", Table: "anime", TitleCol: "title_cn", HasViewCount: true, TagTable: "anime_tags", TagFK: "anime_id"},
	{Type: "drama", Table: "drama", TitleCol: "title_cn", HasViewCount: true, TagTable: "drama_tags", TagFK: "drama_id"},
	{Type: "av", Table: "av", TitleCol: "title", HasViewCount: true, TagTable: "av_tags", TagFK: "av_id"},
	{Type: "ura_anime", Table: "ura_anime", TitleCol: "title_jp", HasViewCount: true, TagTable: "ura_anime_tags", TagFK: "ura_anime_id"},
	{Type: "movie", Table: "movie", TitleCol: "title_cn", HasViewCount: true, TagTable: "movie_tags", TagFK: "movie_id"},
	{Type: "threed", Table: "threed", TitleCol: "title", HasViewCount: true, TagTable: "threed_tags", TagFK: "threed_id"},
	{Type: "clip", Table: "clip", TitleCol: "title", HasViewCount: true, TagTable: "clip_tags", TagFK: "clip_id"},
	{Type: "album", Table: "albums", TitleCol: "title", HasViewCount: false},
}

// lookupMediaTable 按类型名取注册项。
//
// 这是所有拼表名 SQL 的【唯一】入口 —— 外部输入只有先在这里命中白名单,
// 其 Table/列名才会进 SQL。用户输入本身永远不进 SQL 字符串。
func lookupMediaTable(mediaType string) (mediaTable, error) {
	for _, t := range mediaTables {
		if t.Type == mediaType {
			return t, nil
		}
	}
	return mediaTable{}, fmt.Errorf("未知的媒体类型: %s", mediaType)
}
