package service

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/bukahou/geass-v3/pkg/binuuid"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/pkg/localauth"
)

// 端到端: 真数据库 + 真守卫 + 真 repository。
//
// ⚠️ 为什么必须有这一层, 而不是"单测都绿了就行":
// 前面那些单测用的是内存 store 与桩仓库, 它们证明【编排】是对的。
// 但它们证明不了「计数真的落进了那两张表」「排序规则真的对得上」
// 「repository 的 Bump 真的原子」—— 那些都是数据库的行为。
// 单测全绿而生产不设防, 是完全可能的。
//
//	GEASS_TEST_DB_DSN='bukahou:bukahou123@tcp(192.168.0.20:3306)/geass_v2?parseTime=true' \
//	  go test ./internal/user/service/ -run 登录守卫 -v
func openGuardTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("GEASS_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("未设置 GEASS_TEST_DB_DSN, 跳过端到端测试")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
		// ⚠️ 与生产 (pkg/gormdb) 一致: 把驱动的 1062 翻译成 gorm.ErrDuplicatedKey。
		// 少了这一行, 测试库里的唯一冲突是原始错误, 而生产里是哨兵错误 ——
		// 测试替身必须忠实于真实依赖, 否则掩盖的正是这种差异。
		TranslateError: true,
	})
	if err != nil {
		t.Fatalf("连接测试库失败: %v", err)
	}
	return db
}

// stubAuthClient 只在登录成功那一条路径上被调到。
type stubAuthClient struct{}

func (stubAuthClient) Sign(context.Context, map[string]any, time.Duration) (*client.SignResult, error) {
	return &client.SignResult{Token: "stub-token", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

// fakeUserRepo 只实现 Login 用得到的那一个方法。
type fakeUserRepo struct {
	repository.UserRepository
	user *model.User
}

func (f *fakeUserRepo) GetByUsername(_ context.Context, name string) (*model.User, error) {
	if f.user != nil && f.user.Username == name {
		return f.user, nil
	}
	return nil, nil
}

// UpdateLastLogin 在登录成功那条路径上被调到。
func (f *fakeUserRepo) UpdateLastLogin(context.Context, binuuid.ID) error { return nil }

// nopSessionRepo 吞掉建 session —— 本测试验的是退避, 不是会话。
type nopSessionRepo struct{ repository.SessionRepository }

func (nopSessionRepo) Insert(context.Context, *model.Session) error { return nil }

// nopPermRepo 返回空权限集 —— ⭐ 那是普通用户的正常状态, 不是"没实现"。
type nopPermRepo struct {
	repository.PermissionRepository
}

func (nopPermRepo) ListByUserID(context.Context, binuuid.ID) ([]string, error) {
	return []string{}, nil
}

// nopLoginRepo 吞掉登录历史 —— 本测试验的是退避, 不是历史。
type nopLoginRepo struct{ repository.LoginRepository }

func (nopLoginRepo) Insert(context.Context, *model.LoginRecord) error { return nil }

// buildGuardedService 装出一个用【真表】计数的 authService。
func buildGuardedService(t *testing.T, db *gorm.DB, threshold int, user *model.User) AuthService {
	t.Helper()
	guard, err := localauth.New(
		localauth.TrustCloudflare(),
		localauth.AdmitAll(),
		repository.NewFailureStore(db, repository.TableFailureIP),
		repository.NewFailureStore(db, repository.TableFailureAccount),
		localauth.WithCost(bcrypt.MinCost), // 测试用最低 cost, 否则每次登录 80ms
		localauth.WithPolicy(localauth.BackoffPolicy{
			Threshold: threshold, Ceiling: threshold * 2, DecayInterval: time.Hour,
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewAuthService(AuthServiceConfig{},
		&fakeUserRepo{user: user}, nil, nopSessionRepo{}, nopLoginRepo{},
		stubAuthClient{}, nil, nopPermRepo{}, localauth.AdmitAll(), guard, testSessionGuardFor(t, db))
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// ⭐ Test登录守卫_端到端退避
//
// 判据是【行为】: 连续失败到阈值之后, 即便换回正确的错误口令也一律被拒,
// 且计数确实写进了 login_failures_account 那张真表。
func Test登录守卫_端到端退避(t *testing.T) {
	db := openGuardTestDB(t)
	ctx := context.Background()

	const threshold = 4
	// 用带时间戳的用户名, 避免与真实账号或并发的测试撞键。
	username := "guardtest_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	clientIP := "203.0.113." + strconv.Itoa(int(time.Now().UnixNano()%200)+1)

	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := &model.User{
		ID: binuuid.MustNew(), Username: username, PasswordHash: ptrStr(string(hash)),
		Status: model.StatusActive,
	}

	acct := repository.NewFailureStore(db, repository.TableFailureAccount)
	ip := repository.NewFailureStore(db, repository.TableFailureIP)
	t.Cleanup(func() {
		_ = acct.Reset(ctx, username)
		_ = ip.Reset(ctx, clientIP)
	})

	svc := buildGuardedService(t, db, threshold, user)
	login := func(pw string) error {
		_, err := svc.Login(ctx, LoginInput{Username: username, Password: pw, ClientIP: clientIP})
		return err
	}

	t.Run("阈值之前: 逐次失败, 计数写进真表", func(t *testing.T) {
		for i := 1; i <= threshold; i++ {
			if err := login("wrong"); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("第 %d 次应当是 ErrInvalidCredentials, 得到 %v", i, err)
			}
			st, err := acct.Peek(ctx, username)
			if err != nil {
				t.Fatal(err)
			}
			if st.Count != i {
				t.Fatalf("第 %d 次失败后表里计数 = %d, 期望 %d —— "+
					"计数没落库的话退避在多副本下完全不生效", i, st.Count, i)
			}
		}
	})

	t.Run("⭐ 达阈值后: 正确口令也被拒 (IP 维度在 bcrypt 前就拦下了)", func(t *testing.T) {
		// ⚠️ 注意这跟「成功优先于账号退避」不矛盾:
		// 那条说的是【账号】维度, 而这里 IP 维度也已经到阈值 ——
		// IP 维度在 bcrypt 之前就拒了, 根本走不到"成功优先"。
		if err := login("correct-horse"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("IP 维度已达阈值时应当拒绝, 得到 %v", err)
		}
	})

	t.Run("⭐ 退避中被拒不得再计数 (否则可永久锁死)", func(t *testing.T) {
		before, _ := acct.Peek(ctx, username)
		for i := 0; i < 5; i++ {
			_ = login("wrong")
		}
		after, _ := acct.Peek(ctx, username)
		if after.Count != before.Count {
			t.Fatalf("退避中的失败仍在计数: %d → %d —— 计数会无上限增长, 账号被永久锁死",
				before.Count, after.Count)
		}
	})

	t.Run("清零之后恢复正常登录", func(t *testing.T) {
		if err := acct.Reset(ctx, username); err != nil {
			t.Fatal(err)
		}
		if err := ip.Reset(ctx, clientIP); err != nil {
			t.Fatal(err)
		}
		if err := login("correct-horse"); err != nil {
			t.Fatalf("清零后正确口令应当登得进去: %v", err)
		}
		// 成功必须把两个维度都清零 (这里本来就是 0, 验的是没被重新写脏)。
		if st, _ := acct.Peek(ctx, username); st.Count != 0 {
			t.Errorf("登录成功后账号计数 = %d, 期望 0", st.Count)
		}
	})
}

// ⭐ Test登录守卫_IP不可用时端到端降级
//
// 生产上这对应「CF-Connecting-IP 没传到」。判据是登录仍然可用,
// 且账号维度仍在真表里计数 —— 降级只关掉两个维度中的一个。
func Test登录守卫_IP不可用时端到端降级(t *testing.T) {
	db := openGuardTestDB(t)
	ctx := context.Background()

	username := "guarddegr_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	user := &model.User{
		ID: binuuid.MustNew(), Username: username, PasswordHash: ptrStr(string(hash)),
		Status: model.StatusActive,
	}

	acct := repository.NewFailureStore(db, repository.TableFailureAccount)
	ipStore := repository.NewFailureStore(db, repository.TableFailureIP)
	t.Cleanup(func() {
		_ = acct.Reset(ctx, username)
		_ = ipStore.Reset(ctx, "")
	})

	svc := buildGuardedService(t, db, 3, user)
	// ClientIP 留空 = gateway 解析不出来。
	login := func(pw string) error {
		_, err := svc.Login(ctx, LoginInput{Username: username, Password: pw, ClientIP: ""})
		return err
	}

	if err := login("correct-horse"); err != nil {
		t.Fatalf("IP 不可用不应当阻断登录: %v", err)
	}

	for i := 0; i < 2; i++ {
		_ = login("wrong")
	}
	if st, _ := acct.Peek(ctx, username); st.Count != 2 {
		t.Errorf("账号维度计数 = %d, 期望 2 —— 降级不应当连累账号维度", st.Count)
	}

	// ⛔ 空串那一行绝不能被写进去 —— 它会在阈值处把所有来源不明的请求一起拒掉。
	if st, _ := ipStore.Peek(ctx, ""); st.Count != 0 {
		t.Fatalf("空串键被写进了 IP 计数表 (count=%d) —— 自伤式全站拒绝服务", st.Count)
	}
}

func ptrStr(v string) *string { return &v }

// testSessionGuardFor 造一个连【真库】的会话守卫。
func testSessionGuardFor(t *testing.T, db *gorm.DB) *localauth.SessionGuard {
	t.Helper()
	g, err := localauth.NewSessionGuard(
		repository.NewSessionStore(db),
		func(context.Context, string) (localauth.AccountStatus, error) {
			return localauth.AccountStatus{Active: true}, nil
		},
		time.Hour,
	)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// ⭐ Test登录状态_白名单 守的是 2026-09-05 那个生产缺陷的【调用点】。
//
// # 为什么模型层的测试不够
//
// model 的 CanLogin 一直是白名单, 也一直有测试。但两条登录路径当时
// 各自写了 `user.Status == model.StatusBanned`, 根本没走 CanLogin ——
// ⛔ 于是 status=0 的停用账号可以照常登录, 拿到 token 后
// /api/user/info 与 /api/history/list 全部可用(网关只对受限前缀现查权限)。
//
// 也就是说, "停用"当时只影响【刷新】, 不影响【重新登录】—— 等于没停用。
//
// ⚠️ 本测试走 svc.Login, 断言的是那条真实路径的行为, 而不是模型的性质。
// ⛔ 它在 CI 里会因为没有 DSN 而跳过 —— 这是已知代价, 不是疏漏。
func Test登录状态_白名单(t *testing.T) {
	db := openGuardTestDB(t)
	ctx := context.Background()

	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		status    model.Status
		wantLogin bool
	}{
		{"active 可登录", model.StatusActive, true},
		{"⭐ inactive 不可登录 (黑名单写法会漏放这个)", model.StatusInactive, false},
		{"banned 不可登录", model.StatusBanned, false},
		{"⭐ 未知状态默认不可登录", model.Status(99), false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			username := "statustest_" + strconv.FormatInt(time.Now().UnixNano(), 36)
			clientIP := "203.0.113." + strconv.Itoa(int(time.Now().UnixNano()%200)+1)
			user := &model.User{
				ID: binuuid.MustNew(), Username: username,
				PasswordHash: ptrStr(string(hash)), Status: c.status,
			}
			acct := repository.NewFailureStore(db, repository.TableFailureAccount)
			ip := repository.NewFailureStore(db, repository.TableFailureIP)
			t.Cleanup(func() {
				_ = acct.Reset(ctx, username)
				_ = ip.Reset(ctx, clientIP)
			})

			svc := buildGuardedService(t, db, 100, user)
			_, err := svc.Login(ctx, LoginInput{
				Username: username, Password: "correct-horse", ClientIP: clientIP,
			})

			if c.wantLogin {
				if err != nil {
					t.Fatalf("status=%v 应当能登录, got %v", c.status, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("⛔ status=%v 竟然登录成功 —— "+
					"登录路径没走 CanLogin 白名单, '停用'形同虚设", c.status)
			}
			if !errors.Is(err, ErrUserBanned) {
				t.Errorf("status=%v 应当返回 ErrUserBanned, got %v", c.status, err)
			}
		})
	}
}
