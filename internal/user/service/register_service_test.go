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
// 一起写进 INSERT 的列清单, 而 auth_type 是 enum('password','federated') NOT NULL,
// 空串不在枚举里 → TiDB 报 Error 1265 Data truncated → **密码注册整个 500**。
//
// 这类 bug 编译不报错、单看代码也不显眼 (少写一个字段而已), 只有真连 DB 才炸。
// 而 DB 的 DEFAULT 'password' 救不了 —— 默认值只在列缺席时生效, 显式传空串不算缺席。
//
// 所以这里断言的不是"AuthType 不为空", 而是**它必须是 DB 枚举允许的值之一** ——
// 将来若有人写成 "Password" 或 "local", 同样会被抓住。

// dbEnumAuthTypes 与 TiDB 的 enum('password','federated') 一一对应。
// 改 DB 枚举时这里要跟着改, 否则测试会放过非法值。
var dbEnumAuthTypes = map[string]bool{
	model.AuthTypePassword:  true,
	model.AuthTypeFederated: true,
}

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

func TestRegister_SetsValidAuthType(t *testing.T) {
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

	got := repo.inserted.AuthType
	if !dbEnumAuthTypes[got] {
		t.Fatalf("auth_type = %q, 不在 DB 枚举 enum('password','federated') 内\n"+
			"  → 写进 TiDB 会报 Error 1265 Data truncated, 注册返回 500", got)
	}
	if got != model.AuthTypePassword {
		t.Errorf("密码注册的 auth_type 应为 %q, got %q", model.AuthTypePassword, got)
	}
	// 顺带锁住其余非空约束列, 同类漏设同样会静默写坏
	if repo.inserted.Status == "" {
		t.Error("status 为空")
	}
	if repo.inserted.Role == 0 {
		t.Error("role 为 0 (应为 model.RoleNormal)")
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
