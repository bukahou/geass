package shared_test

import (
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/media/shared"
)

// 用来做 DryRun 的最小 model —— 字段与 anime 的关键列同名即可。
type animeProbe struct {
	ID          int64  `gorm:"column:id"`
	TitleCn     string `gorm:"column:title_cn"`
	Description string `gorm:"column:description"`
	CoverURL    string `gorm:"column:cover_url"`
}

func (animeProbe) TableName() string { return "anime" }

// dryRunDB 造一个只生成 SQL、不连库的 GORM 实例。
func dryRunDB(t *testing.T) *gorm.DB {
	t.Helper()
	// SkipInitializeWithVersion: 不去查服务端版本 (没有真实连接);
	// DryRun: 只生成 SQL 不执行; DisableAutomaticPing: 开库时不去 ping。三者合起来全程不连库。
	db, err := gorm.Open(
		mysql.New(mysql.Config{DSN: "dry:run@tcp(127.0.0.1:3306)/x", SkipInitializeWithVersion: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true},
	)
	if err != nil {
		t.Fatalf("构造 DryRun DB 失败: %v", err)
	}
	return db
}

// TestOmitDetailOnlyRemovesDescriptionFromSelect 验证【生成的 SQL 里没有 description】。
//
// 这条断言是本次改动的全部意义所在: 如果 Omit 实际不影响 SELECT 列,
// 那 12 处调用全是安慰剂 —— 载荷一个字节都不会少, 而我们还以为优化了。
func TestOmitDetailOnlyRemovesDescriptionFromSelect(t *testing.T) {
	var items []animeProbe
	stmt := shared.OmitDetailOnly(dryRunDB(t).Model(&animeProbe{})).Find(&items).Statement
	sql := strings.ToLower(stmt.SQL.String())

	if sql == "" {
		t.Fatal("没有生成 SQL, DryRun 没生效")
	}
	if strings.Contains(sql, "description") {
		t.Errorf("SELECT 里仍含 description, Omit 没起作用:\n  %s", sql)
	}
	// 反向断言: 别把该要的列也删了
	for _, col := range []string{"id", "title_cn", "cover_url"} {
		if !strings.Contains(sql, col) {
			t.Errorf("SELECT 里缺少应保留的列 %q:\n  %s", col, sql)
		}
	}
	t.Logf("生成的 SQL: %s", sql)
}

// TestOmitActuallyChangesTheQuery 是【对照组】: 不加 OmitDetailOnly 时,
// GORM 生成的是 `SELECT *` —— 也就是把 description 一并取回。
//
// 为什么需要这一条: 上面那条只断言"SQL 里没有 description 字样"。
// 如果 Omit 完全失效、GORM 照样生成 `SELECT *`, 那条断言【也会通过】,
// 因为 `SELECT *` 里同样不含 "description" 这个字符串。
// 必须比较两种写法生成的 SQL 确实不同, 上面那条断言才有意义。
func TestOmitActuallyChangesTheQuery(t *testing.T) {
	var a, b []animeProbe

	withOmit := shared.OmitDetailOnly(dryRunDB(t).Model(&animeProbe{})).Find(&a).Statement.SQL.String()
	plain := dryRunDB(t).Model(&animeProbe{}).Find(&b).Statement.SQL.String()

	if plain == "" || withOmit == "" {
		t.Fatal("有一侧没生成 SQL")
	}
	if withOmit == plain {
		t.Fatalf("加不加 Omit 生成的 SQL 完全相同, 说明 Omit 没生效:\n  %s", plain)
	}
	// 对照组必须是全列 (SELECT * 或显式含 description), 否则本对照不成立
	if !strings.Contains(plain, "*") && !strings.Contains(strings.ToLower(plain), "description") {
		t.Fatalf("对照组既不是 SELECT * 也不含 description, 无法证明基线会取回该列:\n  %s", plain)
	}
	t.Logf("加 Omit: %s", withOmit)
	t.Logf("不加  : %s", plain)
}
