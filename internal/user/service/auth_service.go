package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/password"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/verification"
	"github.com/bukahou/geass-v3/pkg/localauth"
)

// LoginInput Login 请求参数 (跟 proto 解耦, service 层用 Go 类型)。
type LoginInput struct {
	Username   string
	Password   string
	ClientIP   string
	DeviceInfo string
	UserAgent  string
}

// LoginResult Login 返回。
type LoginResult struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
	User             *model.User
}

// RegisterInput Register 请求参数。
type RegisterInput struct {
	Username string
	Password string
	Nickname string // 可选, 不填用 username
	Email    string
	Code     string // 邮箱验证码 (6 位数字, SendRegisterCode 发到邮箱)
}

// SendRegisterCodeInput 发注册验证码请求参数。
type SendRegisterCodeInput struct {
	Username string
	Email    string
}

// RefreshResult Refresh 返回 (只换 access, 不换 refresh)。
type RefreshResult struct {
	AccessToken     string
	AccessExpiresAt time.Time
}

// 业务错误 (api 层映射 connect.Code)。
var (
	// ErrInvalidCredentials 用户名或密码错 (统一返, 不暴露用户名是否存在 — OWASP 标准)。
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	// ErrUserBanned 用户被封禁。
	ErrUserBanned = errors.New("账号已被封禁")
	// ErrUsernameTaken 注册时用户名已存在。
	ErrUsernameTaken = errors.New("用户名已存在")
	// ErrEmailTaken 注册时邮箱已被占用。
	ErrEmailTaken = errors.New("邮箱已被注册")
	// ErrInvalidCode 注册验证码错误或已过期。
	ErrInvalidCode = errors.New("验证码错误或已过期")
	// ErrInvalidRefreshToken refresh_token 无效或过期。
	ErrInvalidRefreshToken = errors.New("refresh_token 无效或已过期")
)

// AuthService 是登录注册 / Token 生命周期管理的业务层。
type AuthService interface {
	Login(ctx context.Context, input LoginInput) (*LoginResult, error)
	// LoginWithIdentity 第三方身份登录 (见 federated_service.go)。
	// 与 Login 并列而非嵌套: 它们是两条平等的认证路径, 共用同一个出口。
	LoginWithIdentity(ctx context.Context, input FederatedLoginInput) (*LoginResult, error)
	SendRegisterCode(ctx context.Context, input SendRegisterCodeInput) error
	Register(ctx context.Context, input RegisterInput) (*model.User, error)
	Logout(ctx context.Context, refreshToken string) error
	Refresh(ctx context.Context, refreshToken string) (*RefreshResult, error)
}

// AuthServiceConfig 是 AuthService 的运行时参数。
type AuthServiceConfig struct {
	AccessTokenTTL  time.Duration // 短 token, 默认 1h
	RefreshTokenTTL time.Duration // 长 token, 默认 30d
	RegisterCodeTTL time.Duration // 注册验证码 TTL, 默认 10min
}

type authService struct {
	cfg          AuthServiceConfig
	userRepo     repository.UserRepository
	identityRepo repository.IdentityRepository
	sessionRepo  repository.SessionRepository
	loginRepo    repository.LoginRepository
	authClient   client.AuthClient
	verifStore   verification.Store
	mailer       mailer.Mailer

	// admission 是【两条建号入口共用】的准入层: 自助注册与联邦 JIT 建号都过它。
	//
	// ⚠️ 它在 user 服务而【不在 gateway】—— 准入是领域规则, 按项目约定
	// gateway 只做流量编排。放这里还有一个更实在的好处:
	// 两条入口在这一层汇合, 所以 gateway 没有任何绕过它的路径。
	admission localauth.Admission
}

// NewAuthService 工厂构造。
func NewAuthService(
	cfg AuthServiceConfig,
	userRepo repository.UserRepository,
	identityRepo repository.IdentityRepository,
	sessionRepo repository.SessionRepository,
	loginRepo repository.LoginRepository,
	authClient client.AuthClient,
	verifStore verification.Store,
	mailerSvc mailer.Mailer,
	admission localauth.Admission,
) (AuthService, error) {
	if cfg.AccessTokenTTL <= 0 {
		cfg.AccessTokenTTL = time.Hour
	}
	if cfg.RefreshTokenTTL <= 0 {
		cfg.RefreshTokenTTL = 30 * 24 * time.Hour
	}
	if cfg.RegisterCodeTTL <= 0 {
		cfg.RegisterCodeTTL = 10 * time.Minute
	}

	// ⛔ 准入【没有安全的隐含默认值】, 所以缺它就不予构造。
	//
	// 两个候选默认都是错的: 默认 AdmitAll 是把不安全悄悄变成常态;
	// 默认 AdmitNone 会在没人察觉的情况下关掉注册。
	// 所以这里既不猜也不兜底 —— 让这个决定必须在【装配处】显式写出来,
	// 而那是唯一有人在想「谁能注册」的时刻。
	//
	// ⚠️ 这也是 NewAuthService 从「直接返回」改成「返回 error」的唯一原因:
	// 运行期检查仍允许「代码写完、上线才发现起不来」, 而这一层要的是
	// 装配时就必须做出选择。
	if admission == nil {
		return nil, errors.New("必须显式传入 localauth.Admission (开放注册请显式写 AdmitAll())")
	}

	return &authService{
		cfg:          cfg,
		userRepo:     userRepo,
		identityRepo: identityRepo,
		sessionRepo:  sessionRepo,
		loginRepo:    loginRepo,
		authClient:   authClient,
		verifStore:   verifStore,
		mailer:       mailerSvc,
		admission:    admission,
	}, nil
}

// ============ Login ============

func (s *authService) Login(ctx context.Context, input LoginInput) (*LoginResult, error) {
	// 1. 查用户
	user, err := s.userRepo.GetByUsername(ctx, input.Username)
	if err != nil {
		return nil, err
	}

	// 2. 验密码 —— ⛔ 用户不存在时【也要】走完这一步, 不得早退。
	//
	// 早先的写法是 user == nil 就直接 return, 于是:
	//   用户不存在 → 约 20ns 返回
	//   用户存在但密码错 → 一次 bcrypt, 约 36ms 返回
	// 两者差五个数量级, 一次计时就能判定一个用户名在不在 ——
	// 而枚举出有效用户名是爆破的第一步, 它把搜索空间从「用户名×口令」
	// 砍成「口令」。
	//
	// password.Verify 内部对空串/非法 hash 会代换 dummy 跑满等量运算,
	// 所以这里传空串即可, ⛔ 不要在这里自己造 dummy —— 那是第二份摹本。
	storedHash := ""
	if user != nil {
		storedHash = user.Password
	}
	verifyErr := password.Verify(input.Password, storedHash)

	// ⚠️ 分支放在 bcrypt【之后】, 对外是同一个 ErrInvalidCredentials。
	//
	// ⚠️ 残留差异, 如实记下不粉饰: recordLoginAttempt 在 userID==0 时直接 return
	// (user_logins.user_id 是 NOT NULL), 所以「用户不存在」比「密码错误」
	// 少一次 DB 写入。相对 bcrypt 的 36~80ms, 一次插入约 1~5ms, 即残留
	// 约 5~10% 的时间差 —— 比改之前的五个数量级好得多, 但【不是零】。
	//
	// ⛔ 不要在这里给不存在的用户补一次假插入来"抹平" —— 那会往
	// user_logins 里灌攻击者可任意扩张的垃圾行。正确的去处是
	// localauth 的 AuditHook: 它按用户名发事件, 不需要 user_id,
	// 所以能在不动表结构的前提下既记审计又不制造差异。
	//
	// ⚠️ 同一处还有一个【非时序】的缺口: 用户不存在时【一条日志都不写】,
	// 于是枚举用户名在 user_logins 里是完全无痕的。同样由 AuditHook 补。
	if user == nil {
		s.recordLoginAttempt(ctx, 0, input, model.LoginStatusFailed, "用户不存在")
		return nil, ErrInvalidCredentials
	}
	if verifyErr != nil {
		// Verify 只返回 nil 或 ErrMismatch —— 联邦账号 (password 为空串)
		// 也走这条路, 而不再像早先那样冒泡成 500。
		s.recordLoginAttempt(ctx, user.ID, input, model.LoginStatusFailed, "密码错误")
		return nil, ErrInvalidCredentials
	}

	// 3. 检查状态
	if user.Status == model.StatusBanned {
		s.recordLoginAttempt(ctx, user.ID, input, model.LoginStatusFailed, "账号已封禁")
		return nil, ErrUserBanned
	}

	// 4~6. 签票 + 建 session + 记日志 —— 与第三方登录【共用同一段】
	return s.issueSession(ctx, user, input)
}

// issueSession 认证已通过之后的收尾: 签 access_token → 建 session → 记日志。
//
// # 为什么抽出来
//
// geass 有两条认证路径 —— 本地密码 与 akasha 第三方 —— 但它们只应该有
// 【一个出口】: 不管从哪条路进来, 用户拿到的都是 geass 自己签的同一种 token,
// 网关也只认这一种格式。这正是"换票式"接入的核心。
//
// 抽成共用函数不只是省代码: 它让"出口只有一个"成为【结构上的事实】而非
// 约定。将来给登录加东西 (比如风控、设备指纹) 时, 两条路径不可能漏掉一条。
//
// 调用前必须已经确认: 用户存在、状态正常、身份可信。本函数不做任何认证判断。
func (s *authService) issueSession(ctx context.Context, user *model.User, input LoginInput) (*LoginResult, error) {
	claims := map[string]any{
		"userId":   user.ID,
		"username": user.Username,
		"role":     user.Role,
	}
	signResult, err := s.authClient.Sign(ctx, claims, s.cfg.AccessTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("签发 access_token 失败: %w", err)
	}

	refreshToken, err := verification.GenerateToken()
	if err != nil {
		return nil, fmt.Errorf("生成 refresh_token 失败: %w", err)
	}

	refreshExpiresAt := time.Now().Add(s.cfg.RefreshTokenTTL)
	session := &model.Session{
		UserID:       user.ID,
		SessionToken: signResult.Token, // 审计用
		RefreshToken: refreshToken,
		DeviceInfo:   input.DeviceInfo,
		IPAddress:    input.ClientIP,
		UserAgent:    input.UserAgent,
		ExpiresAt:    refreshExpiresAt,
		IsValid:      true,
	}
	if err := s.sessionRepo.Insert(ctx, session); err != nil {
		return nil, fmt.Errorf("创建 session 失败: %w", err)
	}

	s.recordLoginAttempt(ctx, user.ID, input, model.LoginStatusSuccess, "")
	if err := s.userRepo.UpdateLastLogin(ctx, user.ID); err != nil {
		// 非关键路径, 失败仅记日志不阻塞
		_ = err
	}

	return &LoginResult{
		AccessToken:      signResult.Token,
		RefreshToken:     refreshToken,
		AccessExpiresAt:  signResult.ExpiresAt,
		RefreshExpiresAt: refreshExpiresAt,
		User:             user,
	}, nil
}

// recordLoginAttempt 写一条登录日志 (成功 / 失败都写, 失败时 userID 可能是 0)。
func (s *authService) recordLoginAttempt(ctx context.Context, userID int64, input LoginInput, status, failureReason string) {
	// 跟 Java 一致: 找不到用户时 (userID=0) 跳过, 因为 user_logins.user_id 是 NOT NULL
	if userID == 0 {
		return
	}

	rec := &model.LoginRecord{
		UserID:        userID,
		IPAddress:     input.ClientIP,
		DeviceInfo:    input.DeviceInfo,
		LoginStatus:   status,
		FailureReason: failureReason,
	}
	_ = s.loginRepo.Insert(ctx, rec) // 失败仅丢日志, 不影响主流程
}

// ============ Logout ============

func (s *authService) Logout(ctx context.Context, refreshToken string) error {
	_, err := s.sessionRepo.RevokeByRefreshToken(ctx, refreshToken)
	// 即使 token 不存在也返成功 (幂等 logout, 安全友好)
	return err
}

// ============ Refresh ============

func (s *authService) Refresh(ctx context.Context, refreshToken string) (*RefreshResult, error) {
	// 1. 查 session
	session, err := s.sessionRepo.GetByRefreshToken(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, ErrInvalidRefreshToken
	}

	// 2. 查 user (拿最新 role, 防 user 被封禁后还能 refresh)
	user, err := s.userRepo.GetByID(ctx, session.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil || user.Status == model.StatusBanned {
		return nil, ErrUserBanned
	}

	// 3. 调 auth.Sign 出新 access_token
	claims := map[string]any{
		"userId":   user.ID,
		"username": user.Username,
		"role":     user.Role,
	}
	signResult, err := s.authClient.Sign(ctx, claims, s.cfg.AccessTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("签发 access_token 失败: %w", err)
	}

	return &RefreshResult{
		AccessToken:     signResult.Token,
		AccessExpiresAt: signResult.ExpiresAt,
	}, nil
}
