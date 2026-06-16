package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bukahou/geass-v3/internal/user/client"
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
	AccessToken       string
	RefreshToken      string
	AccessExpiresAt   time.Time
	RefreshExpiresAt  time.Time
	User              *model.User
}

// RegisterInput Register 请求参数。
type RegisterInput struct {
	Username string
	Password string
	Nickname string // 可选, 不填用 username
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
	// ErrInvalidRefreshToken refresh_token 无效或过期。
	ErrInvalidRefreshToken = errors.New("refresh_token 无效或已过期")
)

// AuthService 是登录注册 / Token 生命周期管理的业务层。
type AuthService interface {
	Login(ctx context.Context, input LoginInput) (*LoginResult, error)
	Register(ctx context.Context, input RegisterInput) (*model.User, error)
	Logout(ctx context.Context, refreshToken string) error
	Refresh(ctx context.Context, refreshToken string) (*RefreshResult, error)
}

// AuthServiceConfig 是 AuthService 的运行时参数。
type AuthServiceConfig struct {
	AccessTokenTTL  time.Duration // 短 token, 默认 1h
	RefreshTokenTTL time.Duration // 长 token, 默认 30d
}

type authService struct {
	cfg         AuthServiceConfig
	userRepo    repository.UserRepository
	sessionRepo repository.SessionRepository
	loginRepo   repository.LoginRepository
	authClient  client.AuthClient
}

// NewAuthService 工厂构造。
func NewAuthService(
	cfg AuthServiceConfig,
	userRepo repository.UserRepository,
	sessionRepo repository.SessionRepository,
	loginRepo repository.LoginRepository,
	authClient client.AuthClient,
) AuthService {
	if cfg.AccessTokenTTL <= 0 {
		cfg.AccessTokenTTL = time.Hour
	}
	if cfg.RefreshTokenTTL <= 0 {
		cfg.RefreshTokenTTL = 30 * 24 * time.Hour
	}
	return &authService{
		cfg:         cfg,
		userRepo:    userRepo,
		sessionRepo: sessionRepo,
		loginRepo:   loginRepo,
		authClient:  authClient,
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

	// 4. 调 auth.Sign 签 access_token
	claims := map[string]any{
		"userId":   user.ID,
		"username": user.Username,
		"role":     user.Role,
	}
	signResult, err := s.authClient.Sign(ctx, claims, s.cfg.AccessTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("签发 access_token 失败: %w", err)
	}

	// 5. 生成 refresh_token (UUID) + 创建 session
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

	// 6. 写登录日志 + 更新 last_login_at / login_count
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

// ============ Register ============

func (s *authService) Register(ctx context.Context, input RegisterInput) (*model.User, error) {
	// 1. 查重
	exists, err := s.userRepo.ExistsByUsername(ctx, input.Username)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrUsernameTaken
	}

	// 2. BCrypt 哈希
	hashed, err := password.Hash(input.Password)
	if err != nil {
		return nil, err
	}

	// 3. 默认 nickname = username
	name := input.Nickname
	if name == "" {
		name = input.Username
	}

	// 4. Insert
	user := &model.User{
		Username:      input.Username,
		Password:      hashed,
		Name:          name,
		Email:         input.Email,
		Role:          1, // 普通用户
		Status:        model.StatusActive,
		EmailVerified: false,
	}
	if err := s.userRepo.Insert(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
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
