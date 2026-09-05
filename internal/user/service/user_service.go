package service

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/bukahou/geass-v3/pkg/binuuid"
	"github.com/bukahou/geass-v3/pkg/cache"
	"github.com/bukahou/geass-v3/pkg/localauth"

	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/repository"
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
	// ErrNoCurrentSession 判不出当前会话 (access token 缺 sid claim)。
	//
	// ⚠️ 此时"登出其它设备"必须【拒绝】而不是全部登出 ——
	// 后者会把用户自己也踢掉, 那是他按这个按钮时最不希望发生的事。
	ErrNoCurrentSession = errors.New("无法确定当前会话, 请重新登录后再试")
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
	// ErrEmailChangeRequiresVerification 改邮箱必须走验证流程 (批次四 ⑩), 不能从资料接口直接写。
	//
	// ⚠️⚠️ 2026-09-05 生产实测的接管链就从这里开始:
	//   PUT /api/user {email: 攻击者地址} → email 变了而 email_verified 仍为 1
	//   → forgot-password 把重置码发往攻击者地址 → 不需要旧口令即可重置
	// 前提只是"持有一张有效 access token", 它把临时会话访问升级成永久账号接管。
	//
	// ⛔ 不用"改邮箱时置 email_verified=0": 那让用户改完收不到找回邮件却不知道为什么,
	// 是一个半截状态。拒绝是唯一不留半截的做法, 验证流程在批次四 ⑩。
	ErrEmailChangeRequiresVerification = errors.New("修改邮箱需要验证, 请使用改邮箱流程")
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
	// UpdatePassword 改口令 (⑤) 或首次设密 (⑥)。
	//
	// ⚠️ 返回 ChangeOutcome 而不是只返回 error —— 它带着两样调用方【必须】
	// 转发给前端的东西:
	//   ① 泄露警告 (geass 采用警告放行, 丢了等于这个检查不存在)
	//   ② 重签的新 token (改密吊销全部会话含当前, 丢了用户下一次请求就掉线)
	UpdatePassword(ctx context.Context, req PasswordChangeInput) (localauth.ChangeOutcome, error)
	GrantPermission(ctx context.Context, callerUserID, targetUserID binuuid.ID, permission string) error
	RevokePermission(ctx context.Context, callerUserID, targetUserID binuuid.ID, permission string) error
	// ListPermissions 供 gateway 门禁调用。⭐ 空集是正常返回。
	ListPermissions(ctx context.Context, userID binuuid.ID) ([]string, error)
	// ListPermissionsBatch 批量版, 供列表接口避免 N+1。
	ListPermissionsBatch(ctx context.Context, userIDs []binuuid.ID) (map[string][]string, error)
	// AuthContext 一次拿到权限 + 账号是否可用, 供网关门禁调用。
	//
	// ⭐ 合并成一次调用是为了让【封禁在受限前缀上立即生效】而不加任何查询 ——
	// 网关本来就要调一次拿权限。
	AuthContext(ctx context.Context, userID binuuid.ID) (perms []string, active bool, err error)

	// Session
	ListSessions(ctx context.Context, userID binuuid.ID) ([]localauth.SessionRecord, error)
	RevokeSession(ctx context.Context, userID binuuid.ID, sessionID int64) error
	RevokeOtherSessions(ctx context.Context, userID binuuid.ID, currentSessionID string) (int, error)

	// 偏好
	GetSettings(ctx context.Context, userID binuuid.ID) (*model.Setting, error)
	UpdateSettings(ctx context.Context, userID binuuid.ID, s *model.Setting) (*model.Setting, error)

	// 统计 & 审计
	GetStats(ctx context.Context, userID binuuid.ID) (*model.Stats, error)
	ListLoginHistory(ctx context.Context, userID binuuid.ID, page, pageSize int) (*LoginHistoryPage, error)

	// 邮箱验证
	// RequestEmailChange / ConfirmEmailChange 改邮箱 (批次四 ⑩, 18.5.1)。
	// 旧的 SendVerifyEmail / VerifyEmail 已并入 (用户裁决 D6)。
	RequestEmailChange(ctx context.Context, userID binuuid.ID, newEmail, clientIP string) error
	ConfirmEmailChange(ctx context.Context, in ConfirmEmailChangeInput) (localauth.EmailChangeOutcome, error)

	// 找回密码 (验证码式: ForgotPassword 发码, ResetPassword 验码 + 改密)
	ForgotPassword(ctx context.Context, email, clientIP string) error
	ResetPassword(ctx context.Context, email, code, newPwd string) (localauth.PasswordAdvice, error)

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
	sessions *localauth.SessionGuard
	// passwordGuard 编排改密/首次设密 (§18 ⑤⑥)。
	// ⚠️ 必填 —— 缺了它 UpdatePassword 直接报错, ⛔ 不退回旧实现。
	passwordGuard *localauth.PasswordGuard
	// revocation 让封禁/强制登出对【已签发的 access token】立即生效。
	// ⚠️ nil 表示不启用 —— 退化成等 access TTL 到期。
	revocation *localauth.RevocationChecker
	// recovery / emailChange 批次四的两条编排 (进模块)。
	recovery    *localauth.RecoveryGuard
	emailChange *localauth.EmailChangeGuard
	cache       cache.Cache
	permRepo    repository.PermissionRepository
	cfg         UserServiceConfig
	userRepo    repository.UserRepository
	sessionRepo repository.SessionRepository
	settingRepo repository.SettingRepository
	statsRepo   repository.StatsRepository
	loginRepo   repository.LoginRepository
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
	sessions *localauth.SessionGuard,
	passwordGuard *localauth.PasswordGuard,
	revocation *localauth.RevocationChecker,
	recovery *localauth.RecoveryGuard,
	emailChange *localauth.EmailChangeGuard,
) UserService {
	if cfg.VerifyEmailTTL <= 0 {
		cfg.VerifyEmailTTL = 24 * time.Hour
	}
	if cfg.ResetPasswordTTL <= 0 {
		cfg.ResetPasswordTTL = time.Hour
	}
	return &userService{
		cfg:           cfg,
		userRepo:      userRepo,
		sessionRepo:   sessionRepo,
		settingRepo:   settingRepo,
		statsRepo:     statsRepo,
		loginRepo:     loginRepo,
		permRepo:      permRepo,
		cache:         permCache,
		sessions:      sessions,
		passwordGuard: passwordGuard,
		revocation:    revocation,
		recovery:      recovery,
		emailChange:   emailChange,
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

	// ⛔ email 不能从这里改 —— 见 ErrEmailChangeRequiresVerification。
	//
	// ⚠️ 比较对象是 EmailOrEmpty(): 联邦账号 email 为 NULL, 前端回传 "" 时
	// 视为"没改", 否则它们连昵称都改不了。
	if email != user.EmailOrEmpty() {
		return nil, ErrEmailChangeRequiresVerification
	}

	if err := s.userRepo.UpdateInfo(ctx, userID, name, email); err != nil {
		return nil, err
	}

	// 重读最新数据返回
	return s.userRepo.GetByID(ctx, userID)
}

// PasswordChangeInput 是一次改密/设密请求。
//
// ⚠️ 用 struct 而不是一串位置参数 —— 它有 6 个字段且其中两个是
// "传错了也编译得过"的 string(旧口令/新口令)。位置参数写反一次,
// 得到的是"用新口令当旧口令去校验", 永远失败但看起来像用户输错了。
type PasswordChangeInput struct {
	UserID binuuid.ID
	// OldPassword ⚠️ 首次设密时为空。⛔ 但"能否为空"由服务端按
	// 库里有没有 hash 判定, 不由本字段是否为空决定。
	OldPassword string
	NewPassword string
	// CurrentSessionID 来自 access token 的 sid claim (gateway 注入)。
	// ⭐ 用于改密后立即为当前设备重签; 为空则用户需重新登录。
	CurrentSessionID string
	DeviceInfo       string
	ClientIP         string
}

// UpdatePassword 改口令 / 首次设密。
//
// ⭐ 编排【整个在 localauth.PasswordGuard 里】—— 本方法只做类型转换。
//
// ⚠️ 这不是"薄封装没必要"的那种转发: 改密是一个有顺序要求的序列
// (验旧口令 → 评估新口令 → 写 hash+changedAt → 吊销全部 → 重签),
// 顺序错了会产生没有症状的缺口(先写后验 = 任何人能改任何人的口令)。
// 把顺序放在模块里, 才能被穷举单测守住。
func (s *userService) UpdatePassword(
	ctx context.Context, req PasswordChangeInput,
) (localauth.ChangeOutcome, error) {
	if s.passwordGuard == nil {
		// ⛔ 装配缺失。⚠️ 返回错误而不是退回旧实现 ——
		// "静默降级到一个不吊销会话、不查泄露库的实现"正是本仓
		// 反复付代价的形状。
		return localauth.ChangeOutcome{}, errors.New("改密守卫未装配")
	}
	return s.passwordGuard.Change(ctx, localauth.ChangeRequest{
		UserID:           req.UserID.String(),
		OldPassword:      req.OldPassword,
		NewPassword:      req.NewPassword,
		CurrentSessionID: req.CurrentSessionID,
		DeviceInfo:       req.DeviceInfo,
		ClientIP:         req.ClientIP,
	})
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

// ListSessions 列出该用户的有效会话。
//
// ⭐ 走会话守卫而不是 repo —— 守卫是唯一知道"什么算有效会话"的地方
// (未过期 + is_valid), 两处各判一遍必然漂移。
func (s *userService) ListSessions(ctx context.Context, userID binuuid.ID) ([]localauth.SessionRecord, error) {
	return s.sessions.List(ctx, userID.String())
}

// RevokeSession 登出指定会话。
//
// # 🔴 这里修掉了一个既有的 IDOR
//
// 批次二之前的实现是 `sessionRepo.Revoke(ctx, sessionID)` —— ⛔ 没有 userID 校验。
// 代码注释自己承认了:「v1 简单方案: 直接 revoke, ownership 检查交给 admin 后台」。
//
// ⚠️ 它此前无害【只因为够不着】—— ListSessions/RevokeSession 有实现但没有
// 对外 REST 端点 (§18.2 的"第三态")。而批次二正要把端点接出来,
// ⭐ 不修就等于随功能一起上线一个越权: 任何登录用户都能吊销任何人的会话。
//
// 现在走守卫, 由 SessionStore.RevokeByID 做 (sessionID, userID) 双条件匹配。
func (s *userService) RevokeSession(ctx context.Context, userID binuuid.ID, sessionID int64) error {
	return s.sessions.RevokeOne(ctx, userID.String(), strconv.FormatInt(sessionID, 10))
}

// RevokeOtherSessions 一键登出其它设备。⭐ 保留 currentSessionID 那一条。
//
// ⚠️ currentSessionID 来自 access token 的 sid claim ——
// ⛔ 空串意味着判不出当前会话, 此时【拒绝】而不是"全部登出":
// 后者会把用户自己也踢掉, 而那是他按这个按钮时最不希望发生的事。
func (s *userService) RevokeOtherSessions(ctx context.Context, userID binuuid.ID, currentSessionID string) (int, error) {
	if currentSessionID == "" {
		return 0, ErrNoCurrentSession
	}
	return s.sessions.RevokeOthers(ctx, userID.String(), currentSessionID)
}

func (s *userService) RevokeAllSessions(ctx context.Context, userID binuuid.ID) error {
	if err := s.sessionRepo.RevokeAllByUserID(ctx, userID); err != nil {
		return err
	}
	// ⭐ 同时推进吊销纪元 —— "全部登出"要包括已签发的 access token,
	// ⛔ 否则用户点了"登出所有设备"之后, 那些设备还能继续用满 15 分钟,
	// 而这个按钮的全部意义就是"现在就断掉"。
	if s.revocation != nil {
		if err := s.revocation.RevokeIssuedThrough(ctx, userID.String(), time.Now()); err != nil {
			slog.WarnContext(ctx, "全部登出时推进吊销纪元失败, access token 将延迟到过期后才失效",
				"event", string(localauth.EventRevocationWriteFailed),
				"user_id", userID.String(), "err", err)
		}
	}
	return nil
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

// AuthContext 见接口注释。
//
// ⚠️ 用户查不到时返回 active=false 而【不是】错误 —— 用户没了, 当然不可用。
// ⛔ 报错会让它走上"存储故障"那条分支, 而两者处置相反:
// 前者应当拒绝这一次请求, 后者应当告警并可能重试。
func (s *userService) AuthContext(ctx context.Context, userID binuuid.ID) ([]string, bool, error) {
	perms, err := s.cachedPermissions(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	u, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if u == nil {
		return perms, false, nil
	}
	return perms, u.Status.CanLogin(), nil
}
