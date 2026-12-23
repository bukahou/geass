package service

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/gokit/localauth"
)

// ⭐ 计数表不存在时: 登录必须仍然可用 (且防护降级可见)
//
// 这条决定了【部署顺序】能不能容错: 若表缺失会让登录挂掉,
// 那么"先发布代码后建表"就是一次全站故障。
func Test计数表不存在时登录仍可用(t *testing.T) {
	db := openGuardTestDB(t)
	ctx := context.Background()

	var n int64
	db.Raw(`SELECT COUNT(*) FROM information_schema.TABLES
		WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='login_failures_account'`).Scan(&n)
	if n != 0 {
		t.Skip("本库已有计数表, 该场景不适用 —— 请指向一个没建表的库")
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	user := &model.User{ID: binuuid.MustNew(), Username: "missingtbl", PasswordHash: ptrStr(string(hash)),
		Status: model.StatusActive}

	var events []localauth.AuditEvent
	guard, err := localauth.New(
		localauth.TrustCloudflare(), localauth.AdmitAll(),
		repository.NewFailureStore(db, repository.TableFailureIP), repository.NewFailureStore(db, repository.TableFailureAccount),
		localauth.WithCost(bcrypt.MinCost),
		localauth.WithAuditHook(func(_ context.Context, e localauth.AuditEvent) {
			events = append(events, e)
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewAuthService(AuthServiceConfig{AccessTokenTTL: time.Hour},
		&fakeUserRepo{user: user}, nil, nopSessionRepo{}, nopLoginRepo{},
		stubAuthClient{}, nil, nopPermRepo{}, localauth.AdmitAll(), guard, testSessionGuardFor(t, db), repository.NewSessionStore(db))
	if err != nil {
		t.Fatal(err)
	}

	// ① 正确口令必须仍然登得进去
	if _, err := svc.Login(ctx, LoginInput{
		Username: "missingtbl", Password: "correct-horse", ClientIP: "203.0.113.9",
	}); err != nil {
		t.Fatalf("⛔ 表不存在时登录挂了: %v —— 那样先发代码后建表就是一次全站故障", err)
	}

	// ② 错误口令仍然被拒 (防护降级 ≠ 门大开)
	if _, err := svc.Login(ctx, LoginInput{
		Username: "missingtbl", Password: "wrong", ClientIP: "203.0.113.9",
	}); err == nil {
		t.Fatal("⛔ 表不存在时错误口令被放行了 —— 那是彻底失效, 不是降级")
	}

	// ③ 降级必须可见
	var degraded int
	for _, e := range events {
		if e.Kind.Degraded() {
			degraded++
			t.Logf("降级事件: %s", e.Kind)
		}
	}
	if degraded == 0 {
		t.Fatal("表不存在却没发出任何降级事件 —— 这次防护损失完全不可见")
	}
	t.Logf("✅ 表不存在 → 登录可用 · 错误口令仍被拒 · 发出 %d 条降级事件", degraded)
}
