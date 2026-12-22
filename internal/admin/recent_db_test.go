package admin

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/testdb"
)

// 「最近入库」的入库时刻: 视频各表的 created_at 是 datetime, 存的是 UTC 墙上时间 (入库脚本的会话不设时区);
// drama.created_at 是 timestamp (存的是时刻本身)。连接串 loc=Asia/Tokyo + time_zone=+09:00 读出来:
//   - datetime: 按 JST 解释 ⇒ 不换算会早 9 小时;
//   - timestamp: 会话时区换算后再按 JST 解释 ⇒ 已经正确。
//
// anime 一行 2026-12-08 20:47:12 (UTC 墙上时间) ⇒ 20:47:12Z; drama 一行时刻 15:00:00Z ⇒ 15:00:00Z;
// 合并后 anime 在前 (不换算的话 anime 成了 11:47:12Z, 排到 drama 后面)。
func TestDB_最近入库_datetime按UTC墙上时间_timestamp原样(t *testing.T) {
	db := testdb.Open(t)
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(name, "test") {
		t.Fatalf("库名 %q 不像测试库, 拒绝清表", name)
	}
	clean := func() {
		db.Exec("DELETE FROM anime")
		db.Exec("DELETE FROM drama")
	}
	clean()
	t.Cleanup(clean)

	// 写入走与入库脚本相同的口径: datetime 直接写 UTC 墙上时间; timestamp 按会话时区 (+09:00) 写 JST 墙上时间 = 15:00:00Z。
	if err := db.Exec("INSERT INTO anime (id, title_cn, cover_url, media_folder, created_at) VALUES (901, '晚上入库', 'anime/901/cover.jpg', 'anime/901', '2026-12-08 20:47:12')").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO drama (id, title_cn, cover_url, media_folder, created_at) VALUES (902, '下午入库', 'drama/902/cover.jpg', 'drama/902', '2026-12-09 00:00:00')").Error; err != nil {
		t.Fatal(err)
	}

	var tables []mediaTable
	for _, mt := range []string{"anime", "drama"} {
		tb, err := lookupMediaTable(mt)
		if err != nil {
			t.Fatal(err)
		}
		tables = append(tables, tb)
	}
	rows, err := NewRepository(db).listRecentIn(context.Background(), tables, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("应 2 行, 实际 %d: %+v", len(rows), rows)
	}
	wantAnime := time.Date(2026, 12, 8, 20, 47, 12, 0, time.UTC)
	wantDrama := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	if rows[0].MediaType != "anime" || !rows[0].CreatedAt.Equal(wantAnime) {
		t.Errorf("第一行应是 anime %v (datetime 按 UTC 墙上时间), 实际 %s %v", wantAnime, rows[0].MediaType, rows[0].CreatedAt.UTC())
	}
	if rows[1].MediaType != "drama" || !rows[1].CreatedAt.Equal(wantDrama) {
		t.Errorf("第二行应是 drama %v (timestamp 原样), 实际 %s %v", wantDrama, rows[1].MediaType, rows[1].CreatedAt.UTC())
	}
}

// 注册表的 CreatedAtIsTimestamp 与库里 created_at 的实际列类型一致 (测试库按各服务的 schema.sql 建表)。
// 新加一类时标错了, 它的「最近入库」就会差 9 小时 —— 这里比对的是列类型本身, 不靠记得改注册表。
// 阳性对照: drama 必须查得到且是 timestamp。
func TestDB_注册表的created_at类型与库一致(t *testing.T) {
	db := testdb.Open(t)
	checked := map[string]bool{}
	for _, mt := range mediaTables {
		var dataType string
		if err := db.Raw("SELECT data_type FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = 'created_at'", mt.Table).
			Scan(&dataType).Error; err != nil {
			t.Fatal(err)
		}
		if dataType == "" {
			t.Errorf("测试库里没有 %s.created_at (scripts/ci_test_schema.sh 没建这张表?)", mt.Table)
			continue
		}
		checked[mt.Type] = true
		if isTS := strings.EqualFold(dataType, "timestamp"); isTS != mt.CreatedAtIsTimestamp {
			t.Errorf("%s.created_at 是 %s, 注册表 CreatedAtIsTimestamp = %v", mt.Table, dataType, mt.CreatedAtIsTimestamp)
		}
	}
	if !checked["drama"] || !checked["anime"] {
		t.Fatalf("对照失效: drama / anime 应在测试库里, 实际查到 %v", checked)
	}
}

// 注册表写的列都在库里; 留空的列在库里也确实没有 —— 漏填了的话, 那一类的资料缺口会静默不统计。
func TestDB_注册表的列与库一致(t *testing.T) {
	db := testdb.Open(t)
	has := func(table, column string) bool {
		var n int64
		if err := db.Raw("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?", table, column).
			Scan(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n > 0
	}
	for _, mt := range mediaTables {
		if !has(mt.Table, mt.TitleCol) {
			t.Errorf("%s 没有标题列 %s", mt.Table, mt.TitleCol)
		}
		if mt.TagTable != "" && !has(mt.TagTable, mt.TagFK) {
			t.Errorf("%s 没有外键列 %s", mt.TagTable, mt.TagFK)
		}
		for _, c := range []struct{ registered, usual string }{
			{mt.DescCol, "description"}, {mt.DateCol, "release_date"}, {mt.CoverCol, "cover_url"},
		} {
			if c.registered != "" && !has(mt.Table, c.registered) {
				t.Errorf("%s 没有注册表写的列 %s", mt.Table, c.registered)
			}
			if c.registered == "" && has(mt.Table, c.usual) {
				t.Errorf("%s 有 %s 列, 注册表却留空了", mt.Table, c.usual)
			}
		}
	}
}

// 没有封面列的类型 (音声) 也能出排行, 封面给空串。
func TestDB_排行_没有封面列的类型(t *testing.T) {
	db := testdb.OpenIsolated(t, "voice", "history", "favorites")
	mustExec(t, db, "INSERT INTO voice (id, title, source_md5, audio_fingerprint, media_folder) VALUES (1, 't', '1', '', '/v/1/')",
		"INSERT INTO history (user_id, media_type, media_id) VALUES ("+userOne+", 'voice', 1)")
	rows, err := NewRepository(db).ContentRanking(context.Background(), "voice", "view", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ViewCount != 1 || rows[0].CoverURL != "" {
		t.Errorf("音声排行应有一行、看过 1 人、没有封面, 实际 %+v", rows)
	}
}
