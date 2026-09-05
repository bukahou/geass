package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/verification"
	"github.com/bukahou/geass-v3/pkg/binuuid"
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
	// Permissions 是该用户当前的权限集。
	//
	// ⚠️ 随登录响应一起返回是【给前端渲染用】的, ⛔ 不是门禁依据 ——
	// 门禁每次都现查 (权限不进 token, 见 §22.4 决定④)。
	// 前端拿它决定显不显示某个入口; 真正能不能进由网关说了算。
	Permissions      []string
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
	permRepo     repository.PermissionRepository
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

	// guard 是登录守卫: IP/账号两维退避 + 定时安全的口令校验。
	// ⚠️ bcrypt 的调用点在它内部, 所以本文件【不再】直接调 password.Verify。
	guard *localauth.Guard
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
	permRepo repository.PermissionRepository,
	admission localauth.Admission,
	guard *localauth.Guard,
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
	// ⛔ 守卫同样没有安全的隐含默认值: 缺它就是完全没有爆破防护,
	// 而那正是这一批改动要解决的问题。不予构造。
	if guard == nil {
		return nil, errors.New("必须显式传入 *localauth.Guard")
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
		permRepo:     permRepo,
		admission:    admission,
		guard:        guard,
	}, nil
}

// ============ Login ============

func (s *authService) Login(ctx context.Context, input LoginInput) (*LoginResult, error) {
	// 1~2. 查用户 + 验口令 —— 全部交给守卫。
	//
	// 守卫在一次调用里保证了几条这里自己写很容易写漏的性质:
	//   · IP 维度在 bcrypt 之前拒绝 (否则限流器自己就是放大器)
	//   · 用户不存在时【也跑满】一次等量运算, 消除枚举用户名的时序预言机
	//   · 凭据类失败只有一个错误码, 查库故障单独一个码
	//   · 成功优先于账号退避 (否则任何账号都可被廉价压住)
	//
	// ⚠️ lookup 闭包顺带把查到的 user 接出来 —— 守卫的契约只关心口令哈希,
	// 它不该知道 geass 的 model.User 长什么样。
	var user *model.User
	lookup := func(ctx context.Context, username string) (string, bool, error) {
		u, err := s.userRepo.GetByUsername(ctx, username)
		if err != nil {
			return "", false, err
		}
		if u == nil {
			// ⚠️ 查不到返回 found=false 而【不是】错误 —— 那是正常业务路径。
			// 并入错误会让一次数据库故障在监控里长得跟"所有人都输错密码"一样。
			return "", false, nil
		}
		user = u
		// ⚠️ OIDC 账号 (password_hash 为 NULL) 返回空串是【刻意的】:
		// localauth.Verifier 对非法 hash 会代换 dummy 跑满等量运算并返回 false,
		// 所以既不会 500, 也不会因为返回得快而被识别出来。
		return u.HashOrEmpty(), true, nil
	}

	// ⚠️ input.ClientIP 来自 gateway 解析的 CF-Connecting-IP。
	// 空串 = 解析不出来 → 守卫把 IP 维度降级, 账号维度照常。见 shared.WithClientIP。
	out, gerr := s.guard.Login(ctx, input.ClientIP, input.Username, input.Password, lookup)
	if gerr != nil {
		if localauth.CodeOf(gerr) == localauth.CodeLookupUnavailable {
			// 真的故障 —— ⛔ 不得伪装成凭据失败, 否则一次 DB 故障不可观测。
			return nil, fmt.Errorf("查询用户失败: %w", gerr)
		}
		// 其余一律是凭据类失败: 密码错 / 用户不存在 / 处于退避中,
		// 对外【不可区分】—— 可区分就等于泄漏"这个用户名近期被试过"。
		if user != nil {
			s.recordLoginAttempt(ctx, user.ID, input, model.LoginStatusFailed, "密码错误")
		} else {
			s.recordLoginAttempt(ctx, binuuid.Nil, input, model.LoginStatusFailed, "用户不存在")
		}
		return nil, ErrInvalidCredentials
	}
	if !out.Allowed || user == nil {
		// 守卫说放行但没查出用户 —— 不该发生, 保守拒绝而不是继续。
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
		// ⚠️ 字符串而不是数字。数字 claim 经 JSON 反序列化会变成 float64,
		// 只能精确表示到 2^53 —— UUID 改字符串之后这个隐患结构性消失。
		"userId":   user.ID.String(),
		"username": user.Username,
		// ⛔ 【没有】权限字段, 这是刻意的 (cross-exam §22.4 决定④):
		// 权限进 token 就必然要求"权限变更时吊销全部会话", 否则撤权要等到
		// token 过期才生效。不放进来, 那整条要求就不存在, 改权限即时生效。
		// ⚠️ 谁要把权限塞回 JWT, 必须同时把吊销链路加回来 —— 这两件事绑定。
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

	// ⚠️ 权限随响应返回是给前端【渲染】用的, 不是门禁依据。
	// 读失败不阻断登录 —— 前端少显示一个入口, 好过登不进去;
	// 而真正的门禁在网关, 它会自己现查。
	perms, permErr := s.permRepo.ListByUserID(ctx, user.ID)
	if permErr != nil {
		slog.WarnContext(ctx, "登录时读取权限失败, 响应中权限集将为空",
			"err", permErr, "user_id", user.ID.String())
		perms = []string{}
	}

	return &LoginResult{
		Permissions:      perms,
		AccessToken:      signResult.Token,
		RefreshToken:     refreshToken,
		AccessExpiresAt:  signResult.ExpiresAt,
		RefreshExpiresAt: refreshExpiresAt,
		User:             user,
	}, nil
}

// recordLoginAttempt 写一条登录日志 (成功 / 失败都写, 失败时 userID 可能是 0)。
func (s *authService) recordLoginAttempt(ctx context.Context, userID binuuid.ID, input LoginInput, status, failureReason string) {
	// 跟 Java 一致: 找不到用户时 (userID=0) 跳过, 因为 user_logins.user_id 是 NOT NULL
	if userID.IsZero() {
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
		// ⚠️ 字符串而不是数字。数字 claim 经 JSON 反序列化会变成 float64,
		// 只能精确表示到 2^53 —— UUID 改字符串之后这个隐患结构性消失。
		"userId":   user.ID.String(),
		"username": user.Username,
		// ⛔ 【没有】权限字段, 这是刻意的 (cross-exam §22.4 决定④):
		// 权限进 token 就必然要求"权限变更时吊销全部会话", 否则撤权要等到
		// token 过期才生效。不放进来, 那整条要求就不存在, 改权限即时生效。
		// ⚠️ 谁要把权限塞回 JWT, 必须同时把吊销链路加回来 —— 这两件事绑定。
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
