package service

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/verification"
	"github.com/bukahou/geass-v3/pkg/localauth"
)

// register_service_test.go —— 锁住"新建账号必须显式设 auth_type"这条不变量。
//
// # 这个测试为什么存在
//
// 2026-08-28 生产事故: Register 构造 model.User 时漏了 AuthType, GORM 把 Go 零值 ""
// 一起写进 INSERT, 而 auth_type 是 NOT NULL 枚举 → 密码注册整个 500。
//
// ⭐ 2026-09-05: auth_type 列已随用户模型重建被移除 (改用 password_hash IS NULL)。
// 但**同一个失效形状换了个位置**: status 现在是 NOT NULL TINYINT,
// 而它的零值是 StatusInactive —— 漏设不再是 500, 是【新用户注册完登不进去】。
//
// 症状变了, 病因没变: 「构造结构体时漏一个字段, 而零值恰好是个有害的值」。
// 所以这个测试继续存在, 只是断言对象从 AuthType 换成 Status。
//
// ⚠️ 而 status 零值刻意是 inactive 而不是 active, 正是因为反过来更糟 ——
// 那会让漏赋值产生一个【可登录】的账号 (见 model.Status 的注释)。

// stubUserRepo 只实现 Register 会调到的 3 个方法, 其余靠嵌入接口占位。
type stubUserRepo struct {
	repository.UserRepository
	inserted     *model.User
	existsCalled bool
}

func (s *stubUserRepo) ExistsByUsername(context.Context, string) (bool, error) {
	s.existsCalled = true
	return false, nil
}
func (s stubUserRepo) ExistsByEmail(context.Context, string) (bool, error) { return false, nil }
func (s *stubUserRepo) Insert(_ context.Context, u *model.User) error {
	s.inserted = u
	return nil
}

// stubVerifStore 让验证码校验通过。
type stubVerifStore struct{ code, email string }

func (s stubVerifStore) Set(context.Context, string, verification.Data, time.Duration) error {
	return nil
}
func (s stubVerifStore) Get(_ context.Context, key string) (*verification.Data, error) {
	return &verification.Data{Email: s.email, Code: s.code, Purpose: verification.PurposeRegister}, nil
}
func (s stubVerifStore) Delete(context.Context, string) error { return nil }

func TestRegister_必须显式设置Status(t *testing.T) {
	repo := &stubUserRepo{}
	svc := &authService{
		userRepo:   repo,
		verifStore: stubVerifStore{code: "123456", email: "u@example.com"},
		// ⚠️ 必填: Register 的第 0 步就要过准入。
		// 这里用 AdmitAll 是因为本测试验的是 auth_type 那个字段, 不是准入 ——
		// 准入本身另有测试 (见 TestRegister_必须过准入)。
		admission: localauth.AdmitAll(),
	}

	_, err := svc.Register(context.Background(), RegisterInput{
		Username: "tester",
		Password: "Passw0rd!",
		Email:    "u@example.com",
		Code:     "123456",
	})
	if err != nil {
		t.Fatalf("Register 失败: %v", err)
	}
	if repo.inserted == nil {
		t.Fatal("没有调用 Insert")
	}

	if repo.inserted.Status != model.StatusActive {
		t.Fatalf("注册写入的 status = %v (%s), 期望 StatusActive —— "+
			"漏设的话零值是 inactive, 新用户注册完【登不进去】",
			int8(repo.inserted.Status), repo.inserted.Status)
	}
	// ⭐ 顺带钉住: 密码账号必须有 password_hash, ⛔ 不得是 nil。
	// nil 表示"纯 OIDC 账号", 那会让这个账号永久无法用密码登录。
	if repo.inserted.PasswordHash == nil {
		t.Fatal("密码注册写入的 password_hash 是 nil —— 那表示纯 OIDC 账号, 该用户将永远无法用密码登录")
	}
	// ⭐ 新用户必须有 id (UUIDv7), ⛔ 不得是零值。
	if repo.inserted.ID.IsZero() {
		t.Fatal("注册写入的 id 是零值 UUID —— binuuid.Value 会拒绝它, 注册会直接失败")
	}
	// ⚠️ 其余"非空约束列"的检查: 同类漏设同样会静默写坏。
	if repo.inserted.Username == "" {
		t.Error("username 为空")
	}
	if repo.inserted.Email == nil || *repo.inserted.Email == "" {
		t.Error("email 为空 —— 注册路径上它是验过码的, 不该缺失")
	}
	if !repo.inserted.EmailVerified {
		t.Error("email_verified 应为 true —— 验证码已证明邮箱归属")
	}
}

// ⭐ TestRegister_必须过准入
//
// 判据不只是「返回了错误」, 更是【一行都没写进去】——
// 一个只报错但仍然 Insert 的实现同样能让"返回错误"这条断言通过。
func TestRegister_必须过准入(t *testing.T) {
	repo := &stubUserRepo{}
	svc := &authService{
		userRepo:   repo,
		verifStore: stubVerifStore{code: "123456", email: "u@example.com"},
		admission:  localauth.AdmitNone(),
	}

	_, err := svc.Register(context.Background(), RegisterInput{
		Username: "tester",
		Password: "Passw0rd!",
		Email:    "u@example.com",
		Code:     "123456",
	})
	if err == nil {
		t.Fatal("准入为 AdmitNone 时注册成功了")
	}
	if localauth.CodeOf(err) != localauth.CodeAdmissionDenied {
		t.Errorf("期望 %q, 得到 %q", localauth.CodeAdmissionDenied, localauth.CodeOf(err))
	}
	if repo.inserted != nil {
		t.Fatal("被拒的注册仍然写了一行 —— 准入必须在碰数据库之前")
	}
}

// ⭐ TestRegister_准入在查重之前
//
// 顺序本身是个安全性质: 一个不被允许注册的人, 连「这个用户名有没有被占」
// 都不该能问出来。若准入放在查重之后, 拒绝之前已经回答过一次了。
func TestRegister_准入在查重之前(t *testing.T) {
	// stubUserRepo 的 ExistsByUsername 若被调到就记一笔。
	repo := &stubUserRepo{}
	svc := &authService{
		userRepo:   repo,
		verifStore: stubVerifStore{code: "123456", email: "u@example.com"},
		admission:  localauth.AdmitNone(),
	}
	_, _ = svc.Register(context.Background(), RegisterInput{
		Username: "tester", Password: "Passw0rd!", Email: "u@example.com", Code: "123456",
	})
	if repo.existsCalled {
		t.Error("准入被拒之前先做了查重 —— 那已经泄漏了「用户名是否被占」")
	}
}
