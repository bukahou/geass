package service

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/gokit/localauth"
)

// 业务错误。
var (
	// ErrUserNotFound user 不存在。
	ErrUserNotFound = repository.ErrUserNotFound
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
)

// UserPage 是 ListUsers 的分页返回 (admin)。
type UserPage struct {
	Items    []*model.User
	Total    int64
	Page     int
	PageSize int
}

// UserService 是用户管理 / Session / 邮件 / 管理后台业务层。
type UserService interface {
	// 基础信息
	GetInfo(ctx context.Context, userID binuuid.ID) (*model.User, error)
	Update(ctx context.Context, userID binuuid.ID, name, email string) (*model.User, error)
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

	// 口令与邮箱 (规则在身份内核, 见 credentials.go)
	ChangePassword(ctx context.Context, input PasswordChangeInput) (CredentialChange, error)
	RequestEmailChange(ctx context.Context, userID binuuid.ID, currentSessionID, newEmail string) error
	ConfirmEmailChange(ctx context.Context, userID binuuid.ID, currentSessionID, code string) (EmailChange, error)
	ForgotPassword(ctx context.Context, email string, device localaccount.DeviceCredentials) error
	ResetPassword(ctx context.Context, input PasswordResetInput) (PasswordSet, error)
	Reauthenticate(ctx context.Context, input ReauthInput) (validUntil time.Time, err error)
	// GetSignIn 我用什么登录、能改哪几项 (见 sign_in_info.go)
	GetSignIn(ctx context.Context, userID binuuid.ID, sessionID string) (SignInInfo, error)

	// 管理端的用户列表; 其余管理操作见 AccountAdminService
	ListUsers(ctx context.Context, callerUserID binuuid.ID, page, pageSize int, statusFilter string) (*UserPage, error)
}

type userService struct {
	sessions   *localauth.SessionGuard
	recent     *RecentAuth
	signIns    *SignIns
	local      *localaccount.Accounts
	identities repository.IdentityRepository
	*permissionCache
	userRepo repository.UserRepository
}

// UserServiceConfig 是 UserService 的依赖; 除 PermCache (nil = 不缓存) 都必填。
type UserServiceConfig struct {
	Users       repository.UserRepository
	Permissions repository.PermissionRepository
	PermCache   cache.Cache
	Sessions    *localauth.SessionGuard
	Recent      *RecentAuth
	// SignIns 找回之后登录这台设备, 改口令、改邮箱之后给当前设备换新会话
	SignIns *SignIns
	// Local 口令与邮箱的规则 (身份内核)
	Local *localaccount.Accounts
	// Identities 第三方账号经哪个上游
	Identities repository.IdentityRepository
}

// NewUserService 工厂构造。
func NewUserService(cfg UserServiceConfig) (UserService, error) {
	if cfg.Users == nil || cfg.Permissions == nil || cfg.Sessions == nil || cfg.Recent == nil || cfg.SignIns == nil || cfg.Local == nil || cfg.Identities == nil {
		return nil, errors.New("用户服务缺少依赖")
	}
	return &userService{
		permissionCache: &permissionCache{repo: cfg.Permissions, cache: cfg.PermCache},
		userRepo:        cfg.Users, sessions: cfg.Sessions, recent: cfg.Recent, signIns: cfg.SignIns, local: cfg.Local, identities: cfg.Identities,
	}, nil
}

// ============ 基础信息 ============

func (s *userService) GetInfo(ctx context.Context, userID binuuid.ID) (*model.User, error) {
	return s.userRepo.GetByID(ctx, userID)
}

func (s *userService) Update(ctx context.Context, userID binuuid.ID, name, email string) (*model.User, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// ⛔ email 不能从这里改 —— 见 ErrEmailChangeRequiresVerification。
	//
	// ⚠️ 比较对象是 EmailOrEmpty(): 联邦账号 email 为 NULL, 前端回传 "" 时
	// 视为"没改", 否则它们连昵称都改不了。
	if email != user.EmailOrEmpty() {
		return nil, ErrEmailChangeRequiresVerification
	}

	if err := s.userRepo.UpdateInfo(ctx, userID, name); err != nil {
		return nil, err
	}

	// 重读最新数据返回
	return s.userRepo.GetByID(ctx, userID)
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

// ============ 内部辅助 ============

// ListPermissions 返回用户的权限集。供 gateway 门禁与 User 视图使用。
//
// ⭐ 空集是【正常返回】而不是错误 —— 普通注册用户就没有任何权限 (§22.4)。
// ⛔ 调用方不得把空集解释成"读取失败"; 读取失败会以 error 返回。
func (s *userService) ListPermissions(ctx context.Context, userID binuuid.ID) ([]string, error) {
	return s.cachedPermissions(ctx, userID)
}

// ListPermissionsBatch 批量取权限。⭐ 结果里没有的用户即空集。
func (s *userService) ListPermissionsBatch(ctx context.Context, userIDs []binuuid.ID) (map[string][]string, error) {
	return s.repo.ListByUserIDs(ctx, userIDs)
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
	if errors.Is(err, ErrUserNotFound) {
		return perms, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return perms, u.CanSignIn(), nil
}
