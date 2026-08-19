package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/password"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/internal/user/verification"
)

// 业务错误。
var (
	// ErrUserNotFound user 不存在。
	ErrUserNotFound = errors.New("用户不存在")
	// ErrInvalidStatus admin 改 status 时值不在白名单。
	ErrInvalidStatus = errors.New("status 必须是 active / inactive / banned")
	// ErrInvalidRole admin 改 role 时档位非法。
	ErrInvalidRole = errors.New("role 必须是 1 (普通) / 2 (VIP) / 3 (管理员)")
	// ErrNotAdmin 非 admin 调 admin only RPC。
	ErrNotAdmin = errors.New("权限不足 (需要 admin)")
	// ErrPasswordOpOnFederated 对第三方账号做密码相关操作。
	//
	// 第三方账号【永远只有一条入口】(上游 IdP), 没有密码也不该有 ——
	// 允许它设置密码等于凭空开出第二条认证路径, 而那条路径的强度
	// 完全由用户自己决定, 与当初选择第三方登录的前提相悖。
	ErrPasswordOpOnFederated = errors.New("第三方账号不支持密码操作")
	// ErrEmailNotSet user 没设 email, 无法发邮件。
	ErrEmailNotSet = errors.New("用户未设置邮箱")
	// ErrInvalidToken 邮件 / 密码重置 token 无效或过期。
	ErrInvalidToken = errors.New("token 无效或已过期")
)

// LoginHistoryPage 是 ListLoginHistory 的分页返回。
type LoginHistoryPage struct {
	Items    []*model.LoginRecord
	Total    int64
	Page     int
	PageSize int
}

// UserPage 是 ListUsers 的分页返回 (admin)。
type UserPage struct {
	Items    []*model.User
	Total    int64
	Page     int
	PageSize int
}

// UserService 是用户管理 / 偏好 / 统计 / 邮件 / 管理后台业务层。
type UserService interface {
	// 基础信息
	GetInfo(ctx context.Context, userID int64) (*model.User, error)
	Update(ctx context.Context, userID int64, name, email string) (*model.User, error)
	UpdatePassword(ctx context.Context, userID int64, oldPwd, newPwd string) error
	UpdateRole(ctx context.Context, callerUserID, targetUserID int64, role int32) error // admin only

	// Session
	ListSessions(ctx context.Context, userID int64) ([]*model.Session, error)
	RevokeSession(ctx context.Context, userID, sessionID int64) error
	RevokeAllSessions(ctx context.Context, userID int64) error

	// 偏好
	GetSettings(ctx context.Context, userID int64) (*model.Setting, error)
	UpdateSettings(ctx context.Context, userID int64, s *model.Setting) (*model.Setting, error)

	// 统计 & 审计
	GetStats(ctx context.Context, userID int64) (*model.Stats, error)
	ListLoginHistory(ctx context.Context, userID int64, page, pageSize int) (*LoginHistoryPage, error)

	// 邮箱验证
	SendVerifyEmail(ctx context.Context, userID int64) error
	VerifyEmail(ctx context.Context, token string) error

	// 找回密码 (验证码式: ForgotPassword 发码, ResetPassword 验码 + 改密)
	ForgotPassword(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, email, code, newPwd string) error

	// admin
	ListUsers(ctx context.Context, callerUserID int64, page, pageSize int, statusFilter string) (*UserPage, error)
	BanUser(ctx context.Context, callerUserID, targetUserID int64, status string) error
}

// UserServiceConfig 是 UserService 的配置 (邮件相关)。
type UserServiceConfig struct {
	FrontendURL      string        // 拼邮件链接用, e.g. "https://geass.bukahou.com"
	VerifyEmailTTL   time.Duration // 邮箱验证 token TTL, 默认 24h
	ResetPasswordTTL time.Duration // 密码重置 token TTL, 默认 1h
}

type userService struct {
	cfg         UserServiceConfig
	userRepo    repository.UserRepository
	sessionRepo repository.SessionRepository
	settingRepo repository.SettingRepository
	statsRepo   repository.StatsRepository
	loginRepo   repository.LoginRepository
	verifStore  verification.Store
	mailer      mailer.Mailer
}

// NewUserService 工厂构造。
func NewUserService(
	cfg UserServiceConfig,
	userRepo repository.UserRepository,
	sessionRepo repository.SessionRepository,
	settingRepo repository.SettingRepository,
	statsRepo repository.StatsRepository,
	loginRepo repository.LoginRepository,
	verifStore verification.Store,
	mailerSvc mailer.Mailer,
) UserService {
	if cfg.VerifyEmailTTL <= 0 {
		cfg.VerifyEmailTTL = 24 * time.Hour
	}
	if cfg.ResetPasswordTTL <= 0 {
		cfg.ResetPasswordTTL = time.Hour
	}
	return &userService{
		cfg:         cfg,
		userRepo:    userRepo,
		sessionRepo: sessionRepo,
		settingRepo: settingRepo,
		statsRepo:   statsRepo,
		loginRepo:   loginRepo,
		verifStore:  verifStore,
		mailer:      mailerSvc,
	}
}

// ============ 基础信息 ============

func (s *userService) GetInfo(ctx context.Context, userID int64) (*model.User, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	return user, nil
}

func (s *userService) Update(ctx context.Context, userID int64, name, email string) (*model.User, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	if err := s.userRepo.UpdateInfo(ctx, userID, name, email); err != nil {
		return nil, err
	}

	// 重读最新数据返回
	return s.userRepo.GetByID(ctx, userID)
}

func (s *userService) UpdatePassword(ctx context.Context, userID int64, oldPwd, newPwd string) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}
	// ⭐ 显式拦下第三方账号。
	//
	// 不这样写也"碰巧"能挡住 —— 它的 password 是空串, bcrypt 会因哈希格式非法
	// 而报错。但那是【副作用】不是判断: 报出来的是 500 而不是"不支持密码操作",
	// 而且将来有人加一个"给没有密码的账号设置初始密码"的便利功能,
	// 这道防线就无声消失了。红线要靠显式判断守着。
	if user.AuthType == model.AuthTypeFederated {
		return ErrPasswordOpOnFederated
	}

	if err := password.Verify(oldPwd, user.Password); err != nil {
		if errors.Is(err, password.ErrMismatch) {
			return ErrInvalidCredentials
		}
		return err
	}

	hashed, err := password.Hash(newPwd)
	if err != nil {
		return err
	}

	return s.userRepo.UpdatePassword(ctx, userID, hashed)
}

func (s *userService) UpdateRole(ctx context.Context, callerUserID, targetUserID int64, role int32) error {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return err
	}

	if !model.IsValidRole(role) {
		return ErrInvalidRole
	}

	target, err := s.userRepo.GetByID(ctx, targetUserID)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrUserNotFound
	}

	return s.userRepo.UpdateRole(ctx, targetUserID, role)
}

// ============ Session ============

func (s *userService) ListSessions(ctx context.Context, userID int64) ([]*model.Session, error) {
	return s.sessionRepo.ListValidByUserID(ctx, userID)
}

func (s *userService) RevokeSession(ctx context.Context, userID, sessionID int64) error {
	// 验 ownership: 必须是自己的 session
	// 用 ListValidByUserID 拉一遍判断 ID 是否属于 user, 或者改 repo 加 GetByID
	// v1 简单方案: 直接 revoke, ownership 检查交给 admin 后台 (后续 P1 加严)
	rows, err := s.sessionRepo.Revoke(ctx, sessionID)
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrInvalidRefreshToken // session 不存在或已失效
	}
	return nil
}

func (s *userService) RevokeAllSessions(ctx context.Context, userID int64) error {
	return s.sessionRepo.RevokeAllByUserID(ctx, userID)
}

// ============ 偏好 ============

func (s *userService) GetSettings(ctx context.Context, userID int64) (*model.Setting, error) {
	setting, err := s.settingRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if setting == nil {
		// lazy: 返默认值, 不强制 insert
		return model.DefaultSetting(userID), nil
	}
	return setting, nil
}

func (s *userService) UpdateSettings(ctx context.Context, userID int64, in *model.Setting) (*model.Setting, error) {
	in.UserID = userID // 强制覆盖, 防止 caller 改别人的
	if err := s.settingRepo.Upsert(ctx, in); err != nil {
		return nil, err
	}
	return s.settingRepo.GetByUserID(ctx, userID)
}

// ============ 统计 & 审计 ============

func (s *userService) GetStats(ctx context.Context, userID int64) (*model.Stats, error) {
	stats, err := s.statsRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if stats == nil {
		return model.DefaultStats(userID), nil
	}
	return stats, nil
}

func (s *userService) ListLoginHistory(ctx context.Context, userID int64, page, pageSize int) (*LoginHistoryPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	items, total, err := s.loginRepo.ListByUserID(ctx, userID, offset, pageSize)
	if err != nil {
		return nil, err
	}

	return &LoginHistoryPage{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// ============ 邮箱验证 ============

func (s *userService) SendVerifyEmail(ctx context.Context, userID int64) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}
	if user.Email == "" {
		return ErrEmailNotSet
	}

	token, err := verification.GenerateToken()
	if err != nil {
		return err
	}

	// 存 token → user_id 映射
	data := verification.Data{
		UserID:   userID,
		Email:    user.Email,
		Purpose:  verification.PurposeVerifyEmail,
		IssuedAt: time.Now(),
	}
	if err := s.verifStore.Set(ctx, token, data, s.cfg.VerifyEmailTTL); err != nil {
		return err
	}

	// 渲染 + 发邮件
	link := fmt.Sprintf("%s/verify-email?token=%s", s.cfg.FrontendURL, token)
	subject, body, err := mailer.RenderVerifyEmail(mailer.TemplateData{
		Username: user.Username,
		Link:     link,
	})
	if err != nil {
		return err
	}

	return s.mailer.Send(ctx, user.Email, subject, body)
}

func (s *userService) VerifyEmail(ctx context.Context, token string) error {
	data, err := s.verifStore.Get(ctx, token)
	if errors.Is(err, verification.ErrNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if data.Purpose != verification.PurposeVerifyEmail {
		return ErrInvalidToken
	}

	if err := s.userRepo.UpdateEmailVerified(ctx, data.UserID, true); err != nil {
		return err
	}

	// 消费后立即删除 (防重放)
	_ = s.verifStore.Delete(ctx, token)
	return nil
}

// ============ 找回密码 ============

// ForgotPassword 发重置密码验证码 (6 位数字, key=email, 10min)。
// 防枚举: 即使 email 不存在也返成功 (只是不发码)。
func (s *userService) ForgotPassword(ctx context.Context, email string) error {
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return err
	}
	if user == nil {
		return nil // 防枚举: 邮箱不存在也返成功, 不发码
	}

	code, err := verification.GenerateCode()
	if err != nil {
		return err
	}

	data := verification.Data{
		UserID:   user.ID,
		Email:    user.Email,
		Code:     code,
		Purpose:  verification.PurposeResetPassword,
		IssuedAt: time.Now(),
	}
	if err := s.verifStore.Set(ctx, user.Email, data, s.cfg.ResetPasswordTTL); err != nil {
		return err
	}

	subject, body, err := mailer.RenderResetCode(mailer.TemplateData{
		Username: user.Username,
		Code:     code,
	})
	if err != nil {
		return err
	}

	return s.mailer.Send(ctx, user.Email, subject, body)
}

// ResetPassword 验证码式重置: 比对 email→code → 改密 → 删码 → 踢所有 session。
// ResetPassword 凭邮箱验证码重置密码。
//
// 第三方账号走不到这里 —— 它的 email 列是 NULL, GetByEmail 查不到。
// 但仍然显式判一次: 依赖"查不到"是依赖另一处实现的细节, 那处一旦改了
// (比如有人让 GetByEmail 也查 upstream_email), 这里会无声失守。
func (s *userService) ResetPassword(ctx context.Context, email, code, newPwd string) error {
	data, err := s.verifStore.Get(ctx, email)
	if errors.Is(err, verification.ErrNotFound) {
		return ErrInvalidCode
	}
	if err != nil {
		return err
	}
	if data.Purpose != verification.PurposeResetPassword || data.Code != code {
		return ErrInvalidCode
	}

	// ⭐ 验证码校验过了, 但还要确认目标账号确实是密码账号。
	//
	// 正常情况下第三方账号走不到这里 (它的 email 是 NULL, ForgotPassword 的
	// GetByEmail 查不到, 压根发不出验证码)。仍然判一次是因为: 依赖"查不到"
	// 等于依赖另一处实现的细节 —— 那处一旦改了 (比如有人让 GetByEmail 也查
	// upstream_email), 这里会【无声失守】, 而失守的后果是第三方账号被凭空
	// 装上一个密码, 多出一条认证路径。
	user, err := s.userRepo.GetByID(ctx, data.UserID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}
	if user.AuthType == model.AuthTypeFederated {
		return ErrPasswordOpOnFederated
	}

	hashed, err := password.Hash(newPwd)
	if err != nil {
		return err
	}

	if err := s.userRepo.UpdatePassword(ctx, data.UserID, hashed); err != nil {
		return err
	}

	// 验证码用完即删 (防重放)
	_ = s.verifStore.Delete(ctx, email)

	// 安全: 改密码后 revoke 所有 session (强制重新登录)
	_ = s.sessionRepo.RevokeAllByUserID(ctx, data.UserID)

	return nil
}

// ============ admin ============

func (s *userService) ListUsers(ctx context.Context, callerUserID int64, page, pageSize int, statusFilter string) (*UserPage, error) {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return nil, err
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	items, total, err := s.userRepo.ListAll(ctx, offset, pageSize, statusFilter)
	if err != nil {
		return nil, err
	}

	return &UserPage{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *userService) BanUser(ctx context.Context, callerUserID, targetUserID int64, status string) error {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return err
	}

	if !model.IsValidStatus(status) {
		return ErrInvalidStatus
	}

	target, err := s.userRepo.GetByID(ctx, targetUserID)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrUserNotFound
	}

	if err := s.userRepo.UpdateStatus(ctx, targetUserID, status); err != nil {
		return err
	}

	// 被封禁时同步 revoke 所有 session
	if status == model.StatusBanned {
		_ = s.sessionRepo.RevokeAllByUserID(ctx, targetUserID)
	}
	return nil
}

// ============ 内部辅助 ============

// requireAdmin 检查 caller 是否是 admin (role >= 9)。
func (s *userService) requireAdmin(ctx context.Context, callerUserID int64) error {
	caller, err := s.userRepo.GetByID(ctx, callerUserID)
	if err != nil {
		return err
	}
	if caller == nil {
		return ErrUserNotFound
	}
	if !model.IsAdmin(caller.Role) {
		return ErrNotAdmin
	}
	return nil
}
