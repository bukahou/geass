package repository

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/pkg/gormdb"
)

// 建号的正确性没法用纯函数验证 —— 它的判据是"数据库里最后剩下什么"。
// 所以这组【需要真实数据库】, 默认跳过:
//
//	GEASS_TEST_DB_DSN="$GEASS_USER_DB_DSN" go test ./internal/user/repository/ -run Federated -v
//
// 单独用一个环境变量而非复用 GEASS_USER_DB_DSN, 是为了让"跑这组测试"必须是
// 一个有意识的动作 —— 它会往库里写数据。
// ⚠️ 必须走 pkg/gormdb 而不是自己 gorm.Open ——
// 否则测试用的是一套【与生产不同】的 GORM 配置, 验出来的行为不作数。
// 这不是假设: TranslateError 就配在那里, 自己开连接会让唯一索引冲突
// 退化成驱动裸错误, 而测试却显示"一切正常"。
func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("GEASS_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("未设置 GEASS_TEST_DB_DSN, 跳过需要数据库的测试")
	}
	db, err := gormdb.NewGormDB(dsn)
	if err != nil {
		t.Fatalf("连接测试数据库失败: %v", err)
	}
	return db
}

func fixture(t *testing.T, db *gorm.DB) (username, subject string) {
	t.Helper()
	tag := fmt.Sprintf("fedtest%d", time.Now().UnixNano())
	t.Cleanup(func() {
		// ⚠️ 按 subject 前缀删, 【不要】JOIN users 去删。
		//
		// 2026-08-19 踩过: 清理原本写成 JOIN users ON i.user_id = u.id,
		// 而变异测试制造出 user_id=0 的行 —— JOIN 匹配不到, 5 条垃圾留在了开发库里。
		//
		// 教训: 清理逻辑若依赖"数据是正确的", 就会在测试【真的发现问题】时失效 ——
		// 而那正是最需要它工作的时候。判据只能用测试自己造的、必然存在的标记。
		db.Exec("DELETE FROM identities WHERE subject LIKE ?", "sub-"+tag+"%")
		db.Exec("DELETE FROM users WHERE username LIKE ?", tag+"%")
	})
	return tag, "sub-" + tag
}

// TestCreateFederatedUser 正常建号: users 与 identities 各一条, 且关联正确。
func TestCreateFederatedUser(t *testing.T) {
	db := testDB(t)
	repo := NewIdentityRepository(db)
	username, subject := fixture(t, db)

	u := &model.User{
		Username: username, Password: "", Name: "Fed Test",
		UpstreamEmail: username + "@example.invalid",
		AuthType:      model.AuthTypeFederated, Status: model.StatusActive, Role: model.RoleNormal,
	}
	id := &model.Identity{Provider: model.ProviderAkasha, Subject: subject}

	if err := repo.CreateFederatedUser(context.Background(), u, id); err != nil {
		t.Fatalf("建号失败: %v", err)
	}
	if u.ID == 0 {
		t.Fatal("users.id 没有回填 —— identities.user_id 会指向 0")
	}

	got, err := repo.GetByProviderSubject(context.Background(), model.ProviderAkasha, subject)
	if err != nil || got == nil {
		t.Fatalf("建好的关联查不到: %v", err)
	}
	if got.UserID != u.ID {
		t.Errorf("identities.user_id = %d, 期望 %d", got.UserID, u.ID)
	}

	// ⭐ email 必须是 NULL 而非空串 —— 唯一索引只豁免 NULL
	var emailIsNull bool
	db.Raw("SELECT email IS NULL FROM users WHERE id = ?", u.ID).Scan(&emailIsNull)
	if !emailIsNull {
		t.Error("email 落成了空串而非 NULL —— 第二个第三方账号会撞 uk_email")
	}
}

// TestCreateFederatedUser_TwoAccountsNoEmail ⭐ 两个第三方账号都没有 email, 不能互撞。
//
// 这条守的是"拆列 + NULL"这个决定的实际效果: 若 email 落成空串,
// uk_email 会把第二个第三方账号直接拒掉 —— 而那时错误信息只会说"重复的 email",
// 排查的人很难想到是 NULL/空串的问题。
func TestCreateFederatedUser_TwoAccountsNoEmail(t *testing.T) {
	db := testDB(t)
	repo := NewIdentityRepository(db)
	username, subject := fixture(t, db)

	for i := range 2 {
		u := &model.User{
			Username: fmt.Sprintf("%s_%d", username, i), AuthType: model.AuthTypeFederated,
			Status: model.StatusActive, Role: model.RoleNormal,
		}
		id := &model.Identity{Provider: model.ProviderAkasha, Subject: fmt.Sprintf("%s-%d", subject, i)}
		if err := repo.CreateFederatedUser(context.Background(), u, id); err != nil {
			t.Fatalf("第 %d 个第三方账号建号失败: %v\n  两个都没有 email, 不该互相冲突", i, err)
		}
	}
}

// TestCreateFederatedUser_NoOrphanOnConflict ⭐ 撞唯一索引时不得留下孤儿 user 行。
//
// akasha 踩过这个坑: 两次独立插入时, 第二个建 identity 失败而第一步的 users 行
// 已经落库 —— 留下占着 username 却没有 identity 指向的记录。
func TestCreateFederatedUser_NoOrphanOnConflict(t *testing.T) {
	db := testDB(t)
	repo := NewIdentityRepository(db)
	username, subject := fixture(t, db)

	first := &model.User{Username: username + "_a", AuthType: model.AuthTypeFederated,
		Status: model.StatusActive, Role: model.RoleNormal}
	if err := repo.CreateFederatedUser(context.Background(),
		first, &model.Identity{Provider: model.ProviderAkasha, Subject: subject}); err != nil {
		t.Fatalf("首次建号失败: %v", err)
	}

	// 同一个 subject 再建一次 —— identities 唯一索引必然拒绝
	second := &model.User{Username: username + "_b", AuthType: model.AuthTypeFederated,
		Status: model.StatusActive, Role: model.RoleNormal}
	if err := repo.CreateFederatedUser(context.Background(),
		second, &model.Identity{Provider: model.ProviderAkasha, Subject: subject}); err == nil {
		t.Fatal("重复的 (provider, subject) 竟然建成功了")
	}

	// ⭐ 判据: 第二次的 users 行必须【一并回滚】
	var n int64
	db.Model(&model.User{}).Where("username = ?", username+"_b").Count(&n)
	if n != 0 {
		t.Errorf("留下了 %d 条孤儿 user 行 —— 占着 username 却没有 identity 指向它\n"+
			"  两步插入必须在同一个事务里", n)
	}
}

// TestCreateFederatedUser_Concurrent 并发首登只应产生一个账号。
func TestCreateFederatedUser_Concurrent(t *testing.T) {
	db := testDB(t)
	repo := NewIdentityRepository(db)
	username, subject := fixture(t, db)

	const racers = 8
	var wg sync.WaitGroup
	errs := make([]error, racers)
	start := make(chan struct{})
	for i := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			u := &model.User{Username: fmt.Sprintf("%s_c%d", username, i), AuthType: model.AuthTypeFederated,
				Status: model.StatusActive, Role: model.RoleNormal}
			errs[i] = repo.CreateFederatedUser(context.Background(),
				u, &model.Identity{Provider: model.ProviderAkasha, Subject: subject})
		}()
	}
	close(start)
	wg.Wait()

	var ok int
	for _, err := range errs {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Errorf("%d 个并发建号中有 %d 个成功, 期望恰好 1 个", racers, ok)
	}

	var users, ids int64
	db.Model(&model.User{}).Where("username LIKE ?", username+"_c%").Count(&users)
	db.Model(&model.Identity{}).Where("subject = ?", subject).Count(&ids)
	if users != 1 || ids != 1 {
		t.Errorf("并发后剩下 %d 条 user / %d 条 identity, 期望各 1 条 —— 多出来的是孤儿", users, ids)
	}
}
