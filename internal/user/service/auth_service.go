package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass-v3/internal/user/client"
	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/password"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/verification"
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
) AuthService {
	if cfg.AccessTokenTTL <= 0 {
		cfg.AccessTokenTTL = time.Hour
	}
	if cfg.RefreshTokenTTL <= 0 {
		cfg.RefreshTokenTTL = 30 * 24 * time.Hour
	}
	if cfg.RegisterCodeTTL <= 0 {
		cfg.RegisterCodeTTL = 10 * time.Minute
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
	}
}

// ============ Login ============

func (s *authService) Login(ctx context.Context, input LoginInput) (*LoginResult, error) {
	// 1. 查用户
	user, err := s.userRepo.GetByUsername(ctx, input.Username)
	if err != nil {
		return nil, err
	}
	if user == nil {
		s.recordLoginAttempt(ctx, 0, input, model.LoginStatusFailed, "用户不存在")
		return nil, ErrInvalidCredentials
	}

	// 2. 验密码
	if err := password.Verify(input.Password, user.Password); err != nil {
		if errors.Is(err, password.ErrMismatch) {
			s.recordLoginAttempt(ctx, user.ID, input, model.LoginStatusFailed, "密码错误")
			return nil, ErrInvalidCredentials
		}
		return nil, err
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

// ============ SendRegisterCode ============

// SendRegisterCode 发注册验证码: fail-fast 查 username + email 重复 → 生成 6 位码
// → 存内存 (key=email, 10min) → 发邮件。用户还不存在, 故 UserID=0。
func (s *authService) SendRegisterCode(ctx context.Context, input SendRegisterCodeInput) error {
	// 1. fail-fast 查重 (用户名 + 邮箱都过才发码, 避免用户收码填完才发现被占)
	if exists, err := s.userRepo.ExistsByUsername(ctx, input.Username); err != nil {
		return err
	} else if exists {
		return ErrUsernameTaken
	}
	if exists, err := s.userRepo.ExistsByEmail(ctx, input.Email); err != nil {
		return err
	} else if exists {
		return ErrEmailTaken
	}

	// 2. 生成 6 位数字验证码
	code, err := verification.GenerateCode()
	if err != nil {
		return err
	}

	// 3. 存内存 (key=email, 一邮箱一活跃码, 重发覆盖)
	data := verification.Data{
		Email:    input.Email,
		Code:     code,
		Purpose:  verification.PurposeRegister,
		IssuedAt: time.Now(),
	}
	if err := s.verifStore.Set(ctx, input.Email, data, s.cfg.RegisterCodeTTL); err != nil {
		return err
	}

	// 4. 发邮件 (noop mailer 会打印到控制台)
	subject, body, err := mailer.RenderRegisterCode(mailer.TemplateData{
		Username: input.Username,
		Code:     code,
	})
	if err != nil {
		return err
	}
	return s.mailer.Send(ctx, input.Email, subject, body)
}

// ============ Register ============

func (s *authService) Register(ctx context.Context, input RegisterInput) (*model.User, error) {
	// 1. 查重 (再查一遍, 防两步之间被抢注的竞态)
	if exists, err := s.userRepo.ExistsByUsername(ctx, input.Username); err != nil {
		return nil, err
	} else if exists {
		return nil, ErrUsernameTaken
	}
	if exists, err := s.userRepo.ExistsByEmail(ctx, input.Email); err != nil {
		return nil, err
	} else if exists {
		return nil, ErrEmailTaken
	}

	// 2. 校验验证码 (key=email, 比对 Code, 确认是注册用途)
	stored, err := s.verifStore.Get(ctx, input.Email)
	if errors.Is(err, verification.ErrNotFound) {
		return nil, ErrInvalidCode
	}
	if err != nil {
		return nil, err
	}
	if stored.Purpose != verification.PurposeRegister || stored.Code != input.Code {
		return nil, ErrInvalidCode
	}

	// 3. BCrypt 哈希
	hashed, err := password.Hash(input.Password)
	if err != nil {
		return nil, err
	}

	// 4. 默认 nickname = username
	name := input.Nickname
	if name == "" {
		name = input.Username
	}

	// 5. Insert (验证码已证明邮箱归属 → email_verified=true)
	user := &model.User{
		Username:      input.Username,
		Password:      hashed,
		Name:          name,
		Email:         input.Email,
		Role:          1, // 普通用户
		Status:        model.StatusActive,
		EmailVerified: true,
	}
	if err := s.userRepo.Insert(ctx, user); err != nil {
		return nil, s.translateRegisterConflict(ctx, input, err)
	}

	// 6. 验证码用完即删 (防重放)
	_ = s.verifStore.Delete(ctx, input.Email)
	return user, nil
}

// ============ Logout ============

// translateRegisterConflict 把"撞唯一索引"翻译成正确的业务错误。
//
// # 为什么需要它
//
// 注册是"先查重, 后插入", 两步之间存在窗口: 两个请求同时注册同一个用户名或
// 邮箱时, 都会查到"不存在", 然后一起插。数据库的唯一索引会拒绝后到的那个 ——
// 这是对的, 它保证了不产生脏数据。
//
// 但如果把这个错误原样上抛, api 层认不出它, 用户会收到【500 服务器错误】。
// 而事实是"这个邮箱刚被人抢注了", 那应该是 400。一次正常的并发撞车被报成
// 服务故障, 既误导用户也误导排查的人。
//
// # 为什么靠重查而不是解析错误
//
// 唯一索引冲突只告诉我们"撞了", 不告诉我们撞的是 username 还是 email。
// 可以去解析错误信息里的索引名, 但那是字符串匹配, 随 MySQL/TiDB 版本与索引
// 改名漂移。重查是问数据库"现在事实如何" —— 事实比错误码可靠。
//
// 重查【必然能查到】而不是碰运气: 撞唯一索引的一方会被数据库阻塞到先来者
// 提交或回滚为止, 所以拿到冲突错误的那一刻, 赢家的行已经提交完毕。
//
// 非唯一索引冲突的错误原样返回 —— 那才是真的服务端故障。
func (s *authService) translateRegisterConflict(ctx context.Context, input RegisterInput, err error) error {
	if !errors.Is(err, gorm.ErrDuplicatedKey) {
		return err
	}
	if taken, qerr := s.userRepo.ExistsByUsername(ctx, input.Username); qerr == nil && taken {
		return ErrUsernameTaken
	}
	if taken, qerr := s.userRepo.ExistsByEmail(ctx, input.Email); qerr == nil && taken {
		return ErrEmailTaken
	}
	// 撞了唯一索引却查不出是哪个 —— 说明有第三个我们不知道的唯一约束,
	// 或者赢家在这两次查询之间被删了。原样上抛比编一个错误答案好。
	return err
}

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
