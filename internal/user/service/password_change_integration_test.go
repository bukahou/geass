package service

import (
	"context"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// Test改密_端到端 走【真库 + 真 CredentialStore + 真 SessionStore】。
//
// ⚠️ 单测用的是内存 store, 它证明了编排是对的, 但证明不了:
//   - password_hash 与 password_changed_at 真的一起落库了
//   - 吊销真的写进了 user_sessions
//
// ⭐ 而 2026-09-05 那四个缺陷全都是"编排没问题、SQL 写错列"——
// 单测全绿而生产 500。所以这一层不能省。
func Test改密_端到端(t *testing.T) {
	db := openGuardTestDB(t)
	ctx := context.Background()

	userRepo := repository.NewUserRepository(db)
	hash, err := bcrypt.GenerateFromPassword([]byte("OldPass@2026"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	id := binuuid.MustNew()
	name := "pwchange_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	mail := name + "@example.invalid"
	hs := string(hash)
	if err := userRepo.Insert(ctx, &model.User{
		Kind: model.KindLocal, ID: id, Username: name, Email: &mail, PasswordHash: &hs,
		Status: model.StatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM user_sessions WHERE user_id = ?", id)
		db.Exec("DELETE FROM users WHERE id = ?", id)
	})

	sessStore := repository.NewSessionStore(db)
	sg, err := localauth.NewSessionGuard(sessStore,
		func(context.Context, string) (localauth.AccountStatus, error) {
			return localauth.AccountStatus{Active: true}, nil
		}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := localauth.NewPasswordGuard(
		repository.NewCredentialStore(db), sg, localauth.NewPasswordPolicy(),
		localauth.WithPasswordCost(bcrypt.MinCost),
	)
	if err != nil {
		t.Fatal(err)
	}

	// 三条会话
	var cur localauth.SessionRecord
	for i := 0; i < 3; i++ {
		_, rec, err := sg.Issue(ctx, localauth.SessionRecord{UserID: id.String()})
		if err != nil {
			t.Fatal(err)
		}
		cur = rec
	}

	out, err := pg.Change(ctx, localauth.ChangeRequest{
		UserID: id.String(), OldPassword: "OldPass@2026", NewPassword: "BrandNew@2026",
		CurrentSessionID: cur.ID,
	})
	if err != nil {
		t.Fatalf("改密失败: %v", err)
	}

	t.Run("⭐ password_hash 与 password_changed_at 都真的落库了", func(t *testing.T) {
		u, err := userRepo.GetByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if u.PasswordHash == nil || *u.PasswordHash == hs {
			t.Error("⛔ password_hash 没变")
		}
		if u.PasswordChangedAt == nil {
			t.Fatal("⛔ password_changed_at 是 NULL —— §7.7 的判据永远不成立, " +
				"所有旧会话【永久有效】且没有任何症状")
		}
		// ⭐ 新 hash 必须能验证新口令 (证明写进去的是有效 bcrypt 而非乱码)
		if bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte("BrandNew@2026")) != nil {
			t.Error("⛔ 库里的 hash 验不过新口令")
		}
	})

	t.Run("⭐ 旧会话全部吊销, 当前设备已重签", func(t *testing.T) {
		if out.RevokedCount != 3 {
			t.Errorf("应吊销 3 条(含当前), got %d", out.RevokedCount)
		}
		if out.NewRefreshToken == "" {
			t.Fatal("⛔ 没有重签 —— 用户会被自己的改密操作踢下线")
		}
		live, err := sessStore.ListByUser(ctx, id.String())
		if err != nil {
			t.Fatal(err)
		}
		if len(live) != 1 {
			t.Fatalf("应只剩重签出的那一条, got %d", len(live))
		}
		if live[0].ID == cur.ID {
			t.Error("⛔ 剩下的是旧的当前会话 —— 它的 CreatedAt 早于改密时刻, " +
				"迟早被 §7.7 干掉, 制造一个延迟发作的掉线")
		}
		// ⭐ 重签出的 refresh 真的能用
		if _, err := sg.Refresh(ctx, out.NewRefreshToken); err != nil {
			t.Errorf("⛔ 重签出的 refresh 不可用: %v", err)
		}
	})

	t.Run("⭐ 旧口令不再能用于改密", func(t *testing.T) {
		if _, err := pg.Change(ctx, localauth.ChangeRequest{
			UserID: id.String(), OldPassword: "OldPass@2026", NewPassword: "Another@2026",
		}); localauth.CodeOf(err) != localauth.CodeInvalidCredentials {
			t.Errorf("旧口令应已失效, got %v", err)
		}
	})
}

// Test首次设密_端到端 验 ⑥: 纯 OIDC 账号 (password_hash IS NULL) 加口令。
func Test首次设密_端到端(t *testing.T) {
	db := openGuardTestDB(t)
	ctx := context.Background()
	userRepo := repository.NewUserRepository(db)

	id := binuuid.MustNew()
	name := "ssoset_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	mail := name + "@example.invalid"
	// ⭐ PasswordHash 为 nil = 纯 OIDC 账号
	if err := userRepo.Insert(ctx, &model.User{
		Kind: model.KindThirdParty, ID: id, Username: name, Email: &mail, Status: model.StatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM user_sessions WHERE user_id = ?", id)
		db.Exec("DELETE FROM users WHERE id = ?", id)
	})

	sg, _ := localauth.NewSessionGuard(repository.NewSessionStore(db),
		func(context.Context, string) (localauth.AccountStatus, error) {
			return localauth.AccountStatus{Active: true}, nil
		}, time.Hour)
	pg, err := localauth.NewPasswordGuard(
		repository.NewCredentialStore(db), sg, localauth.NewPasswordPolicy(),
		localauth.WithPasswordCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}

	// ⭐ 不传旧口令
	if _, err := pg.Change(ctx, localauth.ChangeRequest{
		UserID: id.String(), NewPassword: "FirstPass@2026",
	}); err != nil {
		t.Fatalf("首次设密应当成功: %v", err)
	}
	u, _ := userRepo.GetByID(ctx, id)
	if u.PasswordHash == nil {
		t.Fatal("⛔ password_hash 仍是 NULL")
	}
	if u.IsOIDCOnly() {
		t.Error("⛔ 设完口令后仍被判为纯 OIDC 账号")
	}

	// ⭐ 设过之后就不再是"首次" —— 再改必须验旧口令
	if _, err := pg.Change(ctx, localauth.ChangeRequest{
		UserID: id.String(), NewPassword: "SecondPass@2026",
	}); localauth.CodeOf(err) != localauth.CodeInvalidCredentials {
		t.Errorf("⛔ 设过口令之后再改必须验旧口令, got %v", err)
	}
}

// Test改密后重签的会话不被7_7干掉 是本批次【最容易出错的一处】。
//
// # 为什么单独测
//
// §7.7 的判据是 session.CreatedAt < password_changed_at → 失效。
// 改密时我们先取 changedAt 再建新会话, 所以新会话【应当】更晚 ——
// 但这依赖两个时钟:
//   - changedAt 来自应用进程 (g.now())
//   - session.CreatedAt 也来自应用进程
//
// 若将来有人把任一处改成 DB 的 NOW(), 两个时钟就可能倒挂,
// ⛔ 而症状是"用户改完密码几分钟后莫名掉线", 日志显示
// "会话建立于改密之前" —— 看起来完全正常, 极难归因。
//
// ⚠️ 前面那个端到端测试用的是【永远 Active 且 PasswordChangedAt 为零】的桩,
// 所以它【测不到】这条。这里必须用真实的状态复查语义。
func Test改密后重签的会话不被7_7干掉(t *testing.T) {
	db := openGuardTestDB(t)
	ctx := context.Background()
	userRepo := repository.NewUserRepository(db)

	hash, _ := bcrypt.GenerateFromPassword([]byte("OldPass@2026"), bcrypt.MinCost)
	id := binuuid.MustNew()
	name := "pw77_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	mail := name + "@example.invalid"
	hs := string(hash)
	if err := userRepo.Insert(ctx, &model.User{
		Kind: model.KindLocal, ID: id, Username: name, Email: &mail, PasswordHash: &hs,
		Status: model.StatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM user_sessions WHERE user_id = ?", id)
		db.Exec("DELETE FROM users WHERE id = ?", id)
	})

	// ⭐ 真实的状态复查: 每次都从库里读 password_changed_at, 与生产一致。
	realStatus := func(ctx context.Context, uid string) (localauth.AccountStatus, error) {
		parsed, err := binuuid.Parse(uid)
		if err != nil {
			return localauth.AccountStatus{}, err
		}
		u, err := userRepo.GetByID(ctx, parsed)
		if err != nil {
			return localauth.AccountStatus{}, err
		}
		if u == nil {
			return localauth.AccountStatus{Active: false}, nil
		}
		var changed time.Time
		if u.PasswordChangedAt != nil {
			changed = *u.PasswordChangedAt
		}
		return localauth.AccountStatus{Active: u.Status.CanLogin(), PasswordChangedAt: changed}, nil
	}

	sg, err := localauth.NewSessionGuard(repository.NewSessionStore(db), realStatus, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := localauth.NewPasswordGuard(
		repository.NewCredentialStore(db), sg, localauth.NewPasswordPolicy(),
		localauth.WithPasswordCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}

	oldTok, oldRec, err := sg.Issue(ctx, localauth.SessionRecord{UserID: id.String()})
	if err != nil {
		t.Fatal(err)
	}

	out, err := pg.Change(ctx, localauth.ChangeRequest{
		UserID: id.String(), OldPassword: "OldPass@2026", NewPassword: "BrandNew@2026",
		CurrentSessionID: oldRec.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	// ⭐⭐ 核心断言: 重签出的会话必须能刷新。
	if _, err := sg.Refresh(ctx, out.NewRefreshToken); err != nil {
		t.Fatalf("⛔⛔ 重签出的会话被 §7.7 干掉了 —— 这正是「改完密码几分钟后"+
			"莫名掉线」的形状, 而日志会显示「会话建立于改密之前」, "+
			"看起来完全正常: %v", err)
	}

	// ⭐ 而旧的那条必须真的失效
	if _, err := sg.Refresh(ctx, oldTok); localauth.CodeOf(err) != localauth.CodeInvalidCredentials {
		t.Errorf("旧会话应已失效, got %v", err)
	}

	// ⭐ 时序断言 —— 直接看两个时间戳的先后, 而不是只看行为
	u, _ := userRepo.GetByID(ctx, id)
	live, _ := repository.NewSessionStore(db).ListByUser(ctx, id.String())
	if len(live) == 0 {
		t.Fatal("没有存活会话")
	}
	// ⚠️⚠️ 判据必须与 §7.7 【完全一致】: 它用的是 CreatedAt.Before(changed),
	// 也就是"相等不算失效"。⛔ 这里写成 After() 就比 §7.7 更严, 而更严的
	// 断言会红在一个其实没问题的地方 —— 我第一版就是这么写的。
	//
	// # ⭐ 但这里有一个必须记下来的事实: 安全裕度是【零】
	//
	// password_changed_at 是 datetime(秒精度)。改密与重签相隔几毫秒,
	// 截断之后【落在同一秒】—— 也就是 created_at == password_changed_at。
	//
	// ⛔ 所以谁要是把 §7.7 的判据从 `Before` 改成 `!After`(让"相等"也算失效),
	// 每一个重签出来的会话都会当场失效, 而症状是"改完密码立刻掉线"。
	// 那不是一个边界 bug, 是 100% 复现的 —— 但改判据的人多半以为
	// 自己只是"把边界收严一点"。
	if live[0].CreatedAt.Before(*u.PasswordChangedAt) {
		t.Errorf("⛔ 重签会话的 created_at (%v) 早于 password_changed_at (%v) —— "+
			"两个时钟倒挂了, 用户会在下一次刷新时掉线",
			live[0].CreatedAt, *u.PasswordChangedAt)
	}
	if live[0].CreatedAt.Equal(*u.PasswordChangedAt) {
		t.Logf("ⓘ 两个时间戳相等(datetime 秒精度截断) —— "+
			"这是常态, 说明 §7.7 的『相等不算失效』是重签能活下来的唯一依据: %v",
			live[0].CreatedAt)
	}
}
