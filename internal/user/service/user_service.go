package service

import (
	"context"
	"errors"
	"github.com/bukahou/geass-v3/pkg/binuuid"
	"github.com/bukahou/geass-v3/pkg/cache"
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
	// ErrInvalidPermission 授予的权限值不在本应用的白名单里。
	//
	// ⚠️ 报错而不是照存 —— 一个打错的权限会安静地存进去、永远不命中任何门禁,
	// 而管理员会以为自己授过了。
	ErrInvalidPermission = errors.New("权限值不在允许列表内")
	// ErrNotAdmin 缺少 user:manage 权限。
	ErrNotAdmin = errors.New("权限不足 (需要 user:manage)")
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
	GetInfo(ctx context.Context, userID binuuid.ID) (*model.User, error)
	Update(ctx context.Context, userID binuuid.ID, name, email string) (*model.User, error)
	UpdatePassword(ctx context.Context, userID binuuid.ID, oldPwd, newPwd string) error
	GrantPermission(ctx context.Context, callerUserID, targetUserID binuuid.ID, permission string) error
	RevokePermission(ctx context.Context, callerUserID, targetUserID binuuid.ID, permission string) error
	// ListPermissions 供 gateway 门禁调用。⭐ 空集是正常返回。
	ListPermissions(ctx context.Context, userID binuuid.ID) ([]string, error)
	// ListPermissionsBatch 批量版, 供列表接口避免 N+1。
	ListPermissionsBatch(ctx context.Context, userIDs []binuuid.ID) (map[string][]string, error)

	// Session
	ListSessions(ctx context.Context, userID binuuid.ID) ([]*model.Session, error)
	RevokeSession(ctx context.Context, userID binuuid.ID, sessionID int64) error
	RevokeAllSessions(ctx context.Context, userID binuuid.ID) error

	// 偏好
	GetSettings(ctx context.Context, userID binuuid.ID) (*model.Setting, error)
	UpdateSettings(ctx context.Context, userID binuuid.ID, s *model.Setting) (*model.Setting, error)

	// 统计 & 审计
	GetStats(ctx context.Context, userID binuuid.ID) (*model.Stats, error)
	ListLoginHistory(ctx context.Context, userID binuuid.ID, page, pageSize int) (*LoginHistoryPage, error)

	// 邮箱验证
	SendVerifyEmail(ctx context.Context, userID binuuid.ID) error
	VerifyEmail(ctx context.Context, token string) error

	// 找回密码 (验证码式: ForgotPassword 发码, ResetPassword 验码 + 改密)
	ForgotPassword(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, email, code, newPwd string) error

	// admin
	ListUsers(ctx context.Context, callerUserID binuuid.ID, page, pageSize int, statusFilter string) (*UserPage, error)
	BanUser(ctx context.Context, callerUserID, targetUserID binuuid.ID, status string) error
}

// UserServiceConfig 是 UserService 的配置 (邮件相关)。
type UserServiceConfig struct {
	FrontendURL      string        // 拼邮件链接用, e.g. "https://geass.bukahou.com"
	VerifyEmailTTL   time.Duration // 邮箱验证 token TTL, 默认 24h
	ResetPasswordTTL time.Duration // 密码重置 token TTL, 默认 1h
}

type userService struct {
	cache       cache.Cache
	permRepo    repository.PermissionRepository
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
	permRepo repository.PermissionRepository,
	permCache cache.Cache,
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
		permRepo:    permRepo,
		cache:       permCache,
		verifStore:  verifStore,
		mailer:      mailerSvc,
	}
}

// ============ 基础信息 ============

func (s *userService) GetInfo(ctx context.Context, userID binuuid.ID) (*model.User, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	return user, nil
}

func (s *userService) Update(ctx context.Context, userID binuuid.ID, name, email string) (*model.User, error) {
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

func (s *userService) UpdatePassword(ctx context.Context, userID binuuid.ID, oldPwd, newPwd string) error {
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
	// ⚠️ 判据从 auth_type 列换成 password_hash IS NULL —— 一个事实一个来源。
	// 纯 OIDC 账号【定义上】没有口令可改, 而不是"被一个标志位禁止改"。
	if user.IsOIDCOnly() {
		return ErrPasswordOpOnFederated
	}

	if err := password.Verify(oldPwd, user.HashOrEmpty()); err != nil {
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

// GrantPermission 授予目标用户一条权限。需要 user:manage。
//
// ⛔ 权限值必须是【已知常量之一】—— 不接受任意字符串。
// 允许任意字符串意味着一个打错的权限会安静地存进去、永远不命中任何门禁,
// 而管理员会以为自己授过了。⚠️ 这与"不做部分通配"同源: 都是把
// "看起来生效了但其实没有"这个状态消掉。
func (s *userService) GrantPermission(ctx context.Context, callerUserID, targetUserID binuuid.ID, permission string) error {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return err
	}
	if !isKnownPermission(permission) {
		return ErrInvalidPermission
	}
	target, err := s.userRepo.GetByID(ctx, targetUserID)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrUserNotFound
	}
	if err := s.permRepo.Grant(ctx, targetUserID, permission, &callerUserID); err != nil {
		return err
	}
	s.invalidatePermissions(ctx, targetUserID)
	return nil
}

// RevokePermission 撤销一条权限。
//
// ⭐ 立即生效 —— 权限不在 token 里, 所以不需要吊销会话 (§22.4 决定④)。
// ⚠️ 但缓存必须同步失效, 否则"立即"就退化成"缓存 TTL 之内"。
func (s *userService) RevokePermission(ctx context.Context, callerUserID, targetUserID binuuid.ID, permission string) error {
	if err := s.requireAdmin(ctx, callerUserID); err != nil {
		return err
	}
	if err := s.permRepo.Revoke(ctx, targetUserID, permission); err != nil {
		return err
	}
	// ⭐ 撤销后立刻失效 —— 这一步是"改权限即时生效"的全部依据。
	s.invalidatePermissions(ctx, targetUserID)
	return nil
}

// isKnownPermission 报告是不是本应用认识的权限值。
//
// ⚠️ 白名单而非"非空即可" —— 见 GrantPermission 的注释。
func isKnownPermission(p string) bool {
	switch p {
	case model.PermContentAdult, model.PermContentManage, model.PermUserManage, model.PermAll:
		return true
	default:
		return false
	}
}

// ============ Session ============

func (s *userService) ListSessions(ctx context.Context, userID binuuid.ID) ([]*model.Session, error) {
	return s.sessionRepo.ListValidByUserID(ctx, userID)
}

func (s *userService) RevokeSession(ctx context.Context, userID binuuid.ID, sessionID int64) error {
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

func (s *userService) RevokeAllSessions(ctx context.Context, userID binuuid.ID) error {
	return s.sessionRepo.RevokeAllByUserID(ctx, userID)
}

// ============ 偏好 ============

func (s *userService) GetSettings(ctx context.Context, userID binuuid.ID) (*model.Setting, error) {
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

func (s *userService) UpdateSettings(ctx context.Context, userID binuuid.ID, in *model.Setting) (*model.Setting, error) {
	in.UserID = userID // 强制覆盖, 防止 caller 改别人的
	if err := s.settingRepo.Upsert(ctx, in); err != nil {
		return nil, err
	}
	return s.settingRepo.GetByUserID(ctx, userID)
}

// ============ 统计 & 审计 ============

func (s *userService) GetStats(ctx context.Context, userID binuuid.ID) (*model.Stats, error) {
	stats, err := s.statsRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if stats == nil {
		return model.DefaultStats(userID), nil
	}
	return stats, nil
}

func (s *userService) ListLoginHistory(ctx context.Context, userID binuuid.ID, page, pageSize int) (*LoginHistoryPage, error) {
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

// ============ 内部辅助 ============

// requireAdmin 检查 caller 是否具备人员管理权限。
//
// ⚠️ 这是【纵深防御的第二道】—— gateway 已经按权限门禁过一次。
// 保留它的理由: 门禁是按 URL 前缀配置的, 而配置会漏; 这一道按实际权限判,
// 漏不掉。
//
// ⛔ 读权限失败时【返回错误而不是拒绝也不是放行】:
//   - 当成"没有权限"会让一次 DB 故障看起来像一次越权尝试, 掩盖真实故障
//   - 当成"有权限"就是灾难
//
// 让错误如实冒泡, 由调用方决定怎么呈现。
func (s *userService) requireAdmin(ctx context.Context, callerUserID binuuid.ID) error {
	perms, err := s.cachedPermissions(ctx, callerUserID)
	if err != nil {
		return err
	}
	if !model.NewSet(perms).Has(model.PermUserManage) {
		return ErrNotAdmin
	}
	return nil
}

// ListPermissions 返回用户的权限集。供 gateway 门禁与 User 视图使用。
//
// ⭐ 空集是【正常返回】而不是错误 —— 普通注册用户就没有任何权限 (§22.4)。
// ⛔ 调用方不得把空集解释成"读取失败"; 读取失败会以 error 返回。
func (s *userService) ListPermissions(ctx context.Context, userID binuuid.ID) ([]string, error) {
	return s.cachedPermissions(ctx, userID)
}

// ListPermissionsBatch 批量取权限。⭐ 结果里没有的用户即空集。
func (s *userService) ListPermissionsBatch(ctx context.Context, userIDs []binuuid.ID) (map[string][]string, error) {
	return s.permRepo.ListByUserIDs(ctx, userIDs)
}
