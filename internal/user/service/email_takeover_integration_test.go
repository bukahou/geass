package service

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/verification"
	"github.com/bukahou/geass-v3/pkg/binuuid"
)

// 这两条测试守的是 2026-09-05 生产实测的【账号接管链】:
//
//	PUT /api/user {email: 攻击者地址}       → email 变了, email_verified 仍为 1
//	POST /api/auth/forgot-password {该地址}  → 重置码发往攻击者地址
//	→ 不需要旧口令即可重置 → 受害者被永久锁出
//
// 前提只是"持有一张有效 access token"。链上两处缺口各自独立成立,
// 所以两条测试各守一处 —— ⛔ 只修一处就把另一条删掉是错的。
//
// ⚠️ 走真库: 断言的是【库里的值】与【存储里有没有 key】, 不是"没返回错误"。
// 无 GEASS_TEST_DB_DSN 时跳过。

func newTakeoverService(t *testing.T) (UserService, *verification.MemoryStore, repository.UserRepository) {
	t.Helper()
	db := openGuardTestDB(t)
	userRepo := repository.NewUserRepository(db)
	verif := verification.NewMemoryStore()
	svc := NewUserService(UserServiceConfig{},
		userRepo, repository.NewSessionRepository(db), nil, nil, nil, nil, nil,
		nil, nil, nil, verif, mailer.NewNoopMailer(slog.Default()))
	return svc, verif, userRepo
}

func seedUser(t *testing.T, repo repository.UserRepository, verified bool) *model.User {
	t.Helper()
	id := binuuid.MustNew()
	name := "takeover_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	mail := name + "@example.invalid"
	hash := "$2a$04$abcdefghijklmnopqrstuu"
	u := &model.User{ID: id, Username: name, Email: &mail, PasswordHash: &hash,
		EmailVerified: verified, Status: model.StatusActive}
	if err := repo.Insert(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { openGuardTestDB(t).Exec("DELETE FROM users WHERE id = ?", id) })
	return u
}

// Test接管链1_资料接口不得改邮箱
func Test接管链1_资料接口不得改邮箱(t *testing.T) {
	svc, _, repo := newTakeoverService(t)
	ctx := context.Background()
	u := seedUser(t, repo, true)

	_, err := svc.Update(ctx, u.ID, "新昵称", "attacker@evil.invalid")
	if !errors.Is(err, ErrEmailChangeRequiresVerification) {
		t.Fatalf("⛔ 通过资料接口改邮箱应被拒, got %v —— "+
			"这是接管链的第一步: 换掉恢复地址而 email_verified 仍为 1", err)
	}
	got, _ := repo.GetByID(ctx, u.ID)
	if got.EmailOrEmpty() != u.EmailOrEmpty() || !got.EmailVerified {
		t.Fatalf("⛔ 拒绝了但库里变了: email=%s verified=%v", got.EmailOrEmpty(), got.EmailVerified)
	}

	// ⭐ 同一邮箱 + 改昵称必须仍然可用 —— 否则"拒绝"把正常改资料也堵死了。
	if _, err := svc.Update(ctx, u.ID, "新昵称", u.EmailOrEmpty()); err != nil {
		t.Fatalf("邮箱不变时改昵称应当成功: %v", err)
	}
	got, _ = repo.GetByID(ctx, u.ID)
	if got.DisplayName != "新昵称" {
		t.Error("昵称没改成")
	}
}

// Test接管链2_未验证邮箱不得收到重置码
func Test接管链2_未验证邮箱不得收到重置码(t *testing.T) {
	svc, verif, repo := newTakeoverService(t)
	ctx := context.Background()

	unverified := seedUser(t, repo, false)
	verified := seedUser(t, repo, true)

	// 未验证 → 静默成功, ⭐ 且存储里【没有】码
	if err := svc.ForgotPassword(ctx, unverified.EmailOrEmpty()); err != nil {
		t.Fatalf("未验证邮箱申请找回应静默成功(防枚举), got %v", err)
	}
	if _, err := verif.Get(ctx, unverified.EmailOrEmpty()); !errors.Is(err, verification.ErrNotFound) {
		t.Fatalf("⛔ 未验证邮箱申请找回后存储里【有】码 (err=%v) —— "+
			"这就是接管链的第二步: 重置码发往攻击者刚换上的地址", err)
	}

	// 不存在 → 与上面【逐字节同一处置】
	if err := svc.ForgotPassword(ctx, "nobody@example.invalid"); err != nil {
		t.Fatalf("不存在的邮箱应静默成功, got %v", err)
	}

	// 已验证 → 才有码 (证明检查不是把所有人都拦了)
	if err := svc.ForgotPassword(ctx, verified.EmailOrEmpty()); err != nil {
		t.Fatal(err)
	}
	if _, err := verif.Get(ctx, verified.EmailOrEmpty()); err != nil {
		t.Fatalf("已验证邮箱应当生成重置码, got %v", err)
	}
}
