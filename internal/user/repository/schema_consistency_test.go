package repository

import (
	"context"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/pkg/binuuid"
)

// schema_consistency_test.go —— 防"schema 变了, 拼 SQL 的字符串没跟上"。
//
// # 为什么需要它 (一次把四个功能同时打坏的真实事故)
//
// 2026-09-05 生产实测, 四处写路径在用【已经不存在的列名】拼 SQL:
//
//	Update("password", ...)      → 表里是 password_hash
//	  → 改密 500 · 找回密码 500 (两条路径共用同一个 repo 方法)
//	Updates{"name": ...}         → 表里是 display_name
//	  → PUT /api/user 改资料 500
//	Update("role", ...)          → 该列已随权限表化被删除 (死方法)
//	Updates{"login_count": ...}  → 该列在 user_stats 不在 users
//	  → ⭐ 每一次成功登录都 1054, 整条 UPDATE 回滚, last_login_at 从此不再更新;
//	    而调用方 `_ = err` 把错误吞了, 所以【完全没有症状】
//
// 全部源于阶段 A 重建 users 时改了列名。⚠️ 编译器看不见字符串,
// GORM 也要到运行时执行那条 SQL 才报 1054 —— 四个缺陷活了整整一天,
// 没有任何测试变红, 因为 repository 包当时【没有一条测试打到这些写路径】。
//
// # 两道各自独立的网
//
//	① TestModelTagsMatchSchema —— 每个 gorm:"column:" tag 必须真实存在
//	② TestColumnConstantsMatchSchema —— model 的列名常量必须真实存在
//
// ⛔ 只有 ① 是不够的: 出事的四处都是【查询里硬写的字符串】, 根本不是 tag。
// 所以修复把它们换成了常量, 而 ② 保证常量本身不会写错或过期。
//
// ⚠️ 谁在查询里重新写回字符串字面量, 这两道网都拦不住 —— 那是本文件
// 唯一拦不住的形状, 也是 code review 唯一需要盯的点。
//
// ⚠️ 无 GEASS_TEST_DB_DSN 时跳过 (CI 没有库凭证, 也不该有)。这是已知代价:
// 本地跑得到, CI 跑不到。⛔ 不要因此把它删掉 —— 本地一次红, 好过生产一天。
func openSchemaTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("GEASS_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("未设置 GEASS_TEST_DB_DSN, 跳过 schema 一致性测试")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
		// ⚠️ 与生产 (pkg/gormdb) 一致: 把驱动的 1062 翻译成 gorm.ErrDuplicatedKey。
		// 少了这一行, 测试库里的唯一冲突是原始错误, 而生产里是哨兵错误 ——
		// 测试替身必须忠实于真实依赖, 否则掩盖的正是这种差异。
		TranslateError: true,
	})
	if err != nil {
		t.Fatalf("连库失败: %v", err)
	}
	return db
}

// liveColumns 读真库的列名集合。
func liveColumns(t *testing.T, db *gorm.DB, table string) map[string]bool {
	t.Helper()
	var names []string
	err := db.Raw(`SELECT COLUMN_NAME FROM information_schema.COLUMNS
	               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?`, table).Scan(&names).Error
	if err != nil {
		t.Fatalf("读 %s 的列失败: %v", table, err)
	}
	if len(names) == 0 {
		t.Fatalf("⛔ 表 %s 在库里没有任何列 —— 表名写错了, 或库连错了", table)
	}
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}

var reColumnTag = regexp.MustCompile(`column:([a-z_][a-z0-9_]*)`)

// TestModelTagsMatchSchema 第一道网: 每个 gorm column tag 都必须真实存在。
func TestModelTagsMatchSchema(t *testing.T) {
	db := openSchemaTestDB(t)

	// ⚠️ 新增 model 要加进来。漏加只是"不被检查", 不会报错 ——
	// 与 localauth.AllEventKinds 同一种清单副本风险。
	models := []struct {
		name  string
		table string
		typ   reflect.Type
	}{
		{"User", "users", reflect.TypeOf(model.User{})},
		{"Session", "user_sessions", reflect.TypeOf(model.Session{})},
		{"Permission", "user_permissions", reflect.TypeOf(model.Permission{})},
		{"LoginRecord", "user_logins", reflect.TypeOf(model.LoginRecord{})},
		{"Identity", "identities", reflect.TypeOf(model.Identity{})},
		{"Setting", "user_settings", reflect.TypeOf(model.Setting{})},
		{"Stats", "user_stats", reflect.TypeOf(model.Stats{})},
		{"VerificationToken", "verification_tokens", reflect.TypeOf(model.VerificationToken{})},
	}

	for _, m := range models {
		t.Run(m.name, func(t *testing.T) {
			cols := liveColumns(t, db, m.table)
			for i := 0; i < m.typ.NumField(); i++ {
				f := m.typ.Field(i)
				match := reColumnTag.FindStringSubmatch(f.Tag.Get("gorm"))
				if match == nil {
					continue // 没有 column tag 的字段(如嵌入/忽略)不检查
				}
				if !cols[match[1]] {
					t.Errorf("⛔ %s.%s 的 gorm column %q 在表 %s 里【不存在】—— "+
						"读写这个字段的任何查询都会在运行时 1054",
						m.name, f.Name, match[1], m.table)
				}
			}
		})
	}
}

// TestColumnConstantsMatchSchema 第二道网: 列名常量必须真实存在。
//
// ⭐ 这道网才是对着那次事故的 —— 出事的四处都是查询里硬写的字符串,
// 不是 tag, 所以第一道网【拦不住】它们。
func TestColumnConstantsMatchSchema(t *testing.T) {
	db := openSchemaTestDB(t)
	cols := liveColumns(t, db, "users")
	for _, c := range model.UserColumns() {
		if !cols[c] {
			t.Errorf("⛔ 列名常量 %q 在 users 表里【不存在】—— "+
				"用到它的查询会在运行时 1054", c)
		}
	}
	vcols := liveColumns(t, db, "verification_tokens")
	for _, c := range model.VerificationTokenColumns() {
		if !vcols[c] {
			t.Errorf("⛔ 列名常量 %q 在 verification_tokens 表里【不存在】", c)
		}
	}
}

// TestWritePathsActuallyWrite 第三条: 写路径【真的写进去了】。
//
// ⚠️ 前两道网证明"列名对得上", 但证明不了"这条 UPDATE 真的改了那一行" ——
// 而事故里 UpdatePassword 恰恰是【报错并回滚】, 库里的值纹丝不动。
// ⭐ 所以这条测试断言的是【库里的值变了】, 不是"没返回 error"。
func TestWritePathsActuallyWrite(t *testing.T) {
	db := openSchemaTestDB(t)
	ctx := context.Background()
	repo := NewUserRepository(db)

	mk := func(t *testing.T) *model.User {
		t.Helper()
		id := binuuid.MustNew()
		name := "schematest_" + strconv.FormatInt(time.Now().UnixNano(), 36)
		mail := name + "@example.invalid"
		hash := "$2a$04$originaloriginalorigin"
		u := &model.User{ID: id, Username: name, Email: &mail,
			PasswordHash: &hash, DisplayName: "原昵称", Status: model.StatusActive}
		if err := repo.Insert(ctx, u); err != nil {
			t.Fatalf("建测试用户失败: %v", err)
		}
		t.Cleanup(func() { db.Exec("DELETE FROM users WHERE id = ?", id) })
		return u
	}

	t.Run("⭐ UpdatePassword 真的改了 password_hash", func(t *testing.T) {
		u := mk(t)
		const want = "$2a$04$brandnewbrandnewbrand"
		if err := repo.UpdatePassword(ctx, u.ID, want); err != nil {
			t.Fatalf("⛔ UpdatePassword 报错 —— 改密与找回密码两条路径都会 500: %v", err)
		}
		got, err := repo.GetByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.PasswordHash == nil || *got.PasswordHash != want {
			t.Fatalf("⛔ 没报错但库里没变 —— 更静默的坏法。got=%v want=%q",
				got.PasswordHash, want)
		}
	})

	t.Run("⭐ UpdateInfo 真的改了 display_name 与 email", func(t *testing.T) {
		u := mk(t)
		wantName := "新昵称"
		wantMail := "changed_" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.invalid"
		if err := repo.UpdateInfo(ctx, u.ID, wantName, wantMail); err != nil {
			t.Fatalf("⛔ UpdateInfo 报错 —— PUT /api/user 会 500: %v", err)
		}
		got, err := repo.GetByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.DisplayName != wantName {
			t.Errorf("display_name 没变: got %q want %q "+
				"(对外 API 的 name 字段映射的就是 DisplayName)", got.DisplayName, wantName)
		}
		if got.Email == nil || *got.Email != wantMail {
			t.Errorf("email 没变: got %v want %q", got.Email, wantMail)
		}
	})

	t.Run("⭐ UpdateLastLogin 真的改了 last_login_at", func(t *testing.T) {
		u := mk(t)
		if err := repo.UpdateLastLogin(ctx, u.ID); err != nil {
			t.Fatalf("⛔ UpdateLastLogin 报错 —— 每次登录都会静默失败: %v", err)
		}
		got, err := repo.GetByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.LastLoginAt == nil {
			t.Fatal("⛔ last_login_at 仍是 NULL —— " +
				"登录追踪在数据层就是坏的, 而调用方吞掉了 error, 所以没有症状")
		}
	})
}
