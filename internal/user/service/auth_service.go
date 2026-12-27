package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// LoginInput Login 请求参数 (跟 proto 解耦, service 层用 Go 类型)。来源地址与设备在 ctx 里 (RequestOrigin)。
type LoginInput struct {
	// Identifier 用户名, 或验证过的邮箱
	Identifier string
	Password   string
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

// RefreshResult Refresh 返回。
//
// ⭐ 批次二起【同时换 refresh】—— 字段名沿用, 但语义从"不变"改成"每次都变"。
type RefreshResult struct {
	AccessToken     string
	AccessExpiresAt time.Time
	// RefreshToken ⭐ 每次刷新都是【新的】—— 旧的用过即失效。
	// ⛔ 客户端必须存下它, 否则下一次刷新必然失败。
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// 业务错误 (api 层映射 connect.Code)。注册、口令登录、找回这些由身份内核裁决的, 错误带着它的码 (localaccount.CodeOf), 不在这里另立一套。
var (
	// ErrUserBanned 账号现在不能登录 (停用、封禁, 或已删除)。
	ErrUserBanned = errors.New("账号已停用")
	// ErrInvalidRefreshToken refresh_token 无效或过期。
	ErrInvalidRefreshToken = errors.New("refresh_token 无效或已过期")
)

// AuthService 是登录注册 / Token 生命周期管理的业务层。
type AuthService interface {
	Login(ctx context.Context, input LoginInput) (*LoginResult, error)
	// LoginWithIdentity 第三方身份登录 (见 federated_service.go)。
	// 与 Login 并列而非嵌套: 它们是两条平等的认证路径, 共用同一个出口。
	LoginWithIdentity(ctx context.Context, input FederatedLoginInput) (*LoginResult, error)
	// StartUpstreamSession 身份内核已经核对完上游、找到或建好账号之后的收尾 (见 upstream_session.go)。
	StartUpstreamSession(ctx context.Context, input UpstreamSessionInput) (*LoginResult, error)
	// SendRegisterCode 注册的第一步: 往邮箱发验证码。
	SendRegisterCode(ctx context.Context, username, email string) error
	// Register 注册的第二步。返回新用户 + 注册口令的泄露评估 (警告放行, 必须带给前端)。
	Register(ctx context.Context, input RegisterInput) (*model.User, *localaccount.PasswordAdvice, error)
	Logout(ctx context.Context, refreshToken string) error
	// Refresh 轮换 refresh token。userAgent 只用于给没有设备名的老会话补一次 (可为空)。
	Refresh(ctx context.Context, refreshToken, userAgent string) (*RefreshResult, error)
}

// SessionLookup 按 refresh 哈希查一条有效会话 —— localauth.SessionStore 的只读子集。
//
// 续期用它在轮换【之前】预查会话归属, 好把会失败的读库与签发都挪到写库之前。⛔ 不经它写任何东西。
type SessionLookup interface {
	FindByHash(ctx context.Context, hash []byte) (localauth.SessionRecord, bool, error)
}

// AuthServiceConfig 是 AuthService 的依赖, 都必填。
type AuthServiceConfig struct {
	// Local 本地账号的规则 (身份内核): 注册、口令登录
	Local *localaccount.Accounts
	Users repository.UserRepository
	// Devices 建会话、签令牌; Sessions 与 SessionLookup 背后是同一个会话存储, 后者只读, 给续期预查用
	Devices       *DeviceSessions
	Tokens        *AccessTokens
	Sessions      *localauth.SessionGuard
	SessionLookup SessionLookup
	SessionRepo   repository.SessionRepository
	Logins        *LoginRecorder
	Permissions   repository.PermissionRepository

	// Identities、Admission 只有旧的第三方登录 (LoginWithIdentity) 用
	Identities repository.IdentityRepository
	Admission  localaccount.Admission
}

type authService struct {
	local         *localaccount.Accounts
	devices       *DeviceSessions
	tokens        *AccessTokens
	sessions      *localauth.SessionGuard
	sessionLookup SessionLookup
	sessionRepo   repository.SessionRepository
	logins        *LoginRecorder
	userRepo      repository.UserRepository
	permRepo      repository.PermissionRepository
	identityRepo  repository.IdentityRepository
	admission     localaccount.Admission
}

// NewAuthService 工厂构造。缺任何一样都不予构造: 没有哪一样有安全的隐含默认值 (缺会话守卫 = 没有轮换与重放检测,
// 缺准入 = 谁都能建号……), 而缺了的症状往往是「看起来一切正常」。
func NewAuthService(cfg AuthServiceConfig) (AuthService, error) {
	for name, missing := range map[string]bool{
		"本地账号的内核": cfg.Local == nil, "用户仓储": cfg.Users == nil, "建会话的": cfg.Devices == nil, "签令牌的": cfg.Tokens == nil,
		"会话守卫": cfg.Sessions == nil, "续期预查": cfg.SessionLookup == nil, "会话仓储": cfg.SessionRepo == nil,
		"登录记录": cfg.Logins == nil, "权限仓储": cfg.Permissions == nil, "身份仓储": cfg.Identities == nil, "准入": cfg.Admission == nil,
	} {
		if missing {
			return nil, fmt.Errorf("登录服务缺少依赖: %s", name)
		}
	}
	return &authService{
		local: cfg.Local, devices: cfg.Devices, tokens: cfg.Tokens, sessions: cfg.Sessions, sessionLookup: cfg.SessionLookup,
		sessionRepo: cfg.SessionRepo, logins: cfg.Logins, userRepo: cfg.Users, permRepo: cfg.Permissions,
		identityRepo: cfg.Identities, admission: cfg.Admission,
	}, nil
}

// ============ Login ============

// Login 口令登录。谁能登、锁没锁、口令对不对都由内核裁决 (回答不泄露用户名存不存在, 耗时也一样);
// 失败的登录记录由内核的事件写 (见 identitykernel 的事件处理)。
func (s *authService) Login(ctx context.Context, input LoginInput) (*LoginResult, error) {
	step, err := s.local.SignIn.WithPassword(ctx, localaccount.PasswordSignIn{Identifier: input.Identifier, Password: input.Password})
	if err != nil {
		return nil, err
	}
	auth, err := finished(ctx, step)
	if err != nil {
		return nil, err
	}
	// ⚠️ 拿到结果就建会话, 中间不隔别的步骤: 内核交出结果之前比对过一次口令, 之后换掉的口令挡不住这次登录
	return s.issueSession(ctx, auth.UserID, repository.SessionOrigin{AuthenticatedAt: auth.At})
}

// finished 取出走完的认证结果。还有待办的不算登录成功: 现在的策略不产生待办, 出现了就是配置或数据不对。
func finished(ctx context.Context, step *localaccount.Step) (*localaccount.Authentication, error) {
	if step.State == localaccount.StepDone && step.Done != nil {
		return step.Done, nil
	}
	slog.ErrorContext(ctx, "登录之后还有待办, 而现在没有做待办的页面", "state", string(step.State), "actions", step.Actions)
	return nil, localaccount.NewError(localaccount.CodeActionRequired, "登录之后还有待办")
}

// ============ 注册 ============

func (s *authService) SendRegisterCode(ctx context.Context, username, email string) error {
	if err := s.usernameFree(ctx, username); err != nil {
		return err
	}
	return s.local.Registration.Start(ctx, localaccount.RegistrationStart{Username: username, Email: email})
}

func (s *authService) Register(ctx context.Context, input RegisterInput) (*model.User, *localaccount.PasswordAdvice, error) {
	if err := s.usernameFree(ctx, input.Username); err != nil {
		return nil, nil, err
	}
	out, err := s.local.Registration.Complete(ctx, localaccount.Registration{
		Username: input.Username, Email: input.Email, Code: input.Code, Password: input.Password, Name: input.Nickname,
	})
	if err != nil {
		if out != nil {
			// 账号已经占着用户名与邮箱, 而口令没写进去: 本人注册不了第二次、也找不回, 只能由管理员处理
			slog.ErrorContext(ctx, "账号已经建好, 之后的步骤失败了", "user_id", string(out.UserID), "err", err)
		}
		return nil, nil, err
	}
	uid, err := binuuid.Parse(string(out.UserID))
	if err != nil {
		return nil, nil, fmt.Errorf("新账号的编号不合法: %w", err)
	}
	user, err := s.userRepo.GetByID(ctx, uid)
	if err != nil {
		return nil, nil, fmt.Errorf("读回新账号失败: %w", err)
	}
	var advice *localaccount.PasswordAdvice
	if out.Step != nil {
		advice = out.Step.Advice
	}
	return user, advice, nil
}

// usernameFree 用户名没有被【任何一种】账号占着 (软删的也算)。
//
// 为什么在内核之前先查一次: 两种账号共用唯一约束, 而内核看不见第三方账号 —— 不先查的话, 要到填完验证码、建号撞约束时
// 才说名字被占, 那时验证码已经作废。没开放自助注册时不查, 由内核直接拒绝 (否则拒绝之前先说出了名字有没有人用)。
func (s *authService) usernameFree(ctx context.Context, username string) error {
	name := strings.TrimSpace(username)
	if name == "" || s.local.Policy().Registration != localaccount.RegistrationOpen {
		return nil
	}
	taken, err := s.userRepo.ExistsByUsername(ctx, name)
	if err != nil {
		return fmt.Errorf("%w: %w", localaccount.NewError(localaccount.CodeLookupUnavailable, "查询用户名失败"), err)
	}
	if taken {
		return localaccount.NewError(localaccount.CodeUsernameTaken, "用户名已被占用")
	}
	return nil
}

// issueSession 认证已通过之后的收尾: 建会话、签令牌 (DeviceSessions) → 记登录 → 带上权限。
//
// ⭐ 口令登录与第三方登录 (新旧两条) 只有这一个出口: 不管从哪条路进来, 拿到的都是同一种令牌、同一套会话。
// 调用前必须已经确认身份可信; 账号现在能不能登录由 DeviceSessions 再看一次。
func (s *authService) issueSession(ctx context.Context, userID account.UserID, origin repository.SessionOrigin) (*LoginResult, error) {
	uid, err := binuuid.Parse(string(userID))
	if err != nil {
		return nil, fmt.Errorf("登录的用户编号不合法: %w", err)
	}
	started, err := s.devices.Start(ctx, uid, origin, time.Time{})
	if err != nil {
		return nil, err
	}

	s.logins.RecordSuccess(ctx, uid)
	if err := s.userRepo.UpdateLastLogin(ctx, uid); err != nil {
		// 不影响登录, 但必须留痕: 一个持续失败的非关键写入, 没有这条就完全没有症状
		slog.WarnContext(ctx, "更新最后登录时间失败", "err", err, "user_id", uid.String())
	}

	// ⚠️ 权限随响应返回是给前端【渲染】用的, 不是门禁依据。读失败不阻断登录 —— 前端少显示一个入口, 好过登不进去;
	// 而真正的门禁在网关, 它会自己现查。
	perms, permErr := s.permRepo.ListByUserID(ctx, uid)
	if permErr != nil {
		slog.WarnContext(ctx, "登录时读取权限失败, 响应中权限集将为空",
			"err", permErr, "user_id", uid.String())
		perms = []string{}
	}
	return &LoginResult{
		Permissions: perms, AccessToken: started.AccessToken, RefreshToken: started.RefreshToken,
		AccessExpiresAt: started.AccessExpiresAt, RefreshExpiresAt: started.RefreshExpiresAt, User: started.User,
	}, nil
}

// ============ Logout ============

func (s *authService) Logout(ctx context.Context, refreshToken string) error {
	err := s.sessions.Logout(ctx, refreshToken)
	// 即使 token 不存在也返成功 (幂等 logout, 安全友好)
	return err
}

// ============ Refresh ============

// Refresh 校验并【轮换】refresh token。
//
// ⚠️ 与批次二之前的行为有三处不同, 都是刻意的:
//
//	① ⭐ 返回【新的】refresh —— 旧的用过即失效 (§7.6)
//	② 旧 refresh 再次出现 = 重放 → 该用户【全部会话】被吊销
//	③ 复查账号状态与改密时间戳 (§7.7)
//
// ⛔ 客户端必须存下新的 refresh。不存的话下一次刷新必然失败 ——
// 这是 web 端在 2026-09-05 先行上线的那个改动的理由。
//
// # 顺序: 会失败的事先做完, 最后才轮换
//
// 轮换一提交, 旧 refresh 就进了 prev 列: 之后任何一步失败都只能回 5xx,
// 而客户端照约定拿旧 refresh 重试会被判成重放, 全部会话被吊销。所以:
//
//	① 只读预备 (prepareRefresh): 查会话 → 查用户 → 签 access。失败 = 没写过库, 旧 refresh 原样有效
//	② 轮换 (localauth): 校验 + 作废旧的 + 重放 / 失效分类 + 复查账号状态与改密 —— 判定仍全在这里
//	③ 对账: 轮换出的会话必须就是预查的那一条, 才交出预先签好的 access
//
// ⚠️ 没有拆 localauth 的原子轮换 (校验与作废是同一条语句), 只是在它之前加了只读预查与签发。
// 预查【不做判定】: 查不到会话、账号不可用时照样交给轮换, 由它给出与以前相同的结果 (401 / 吊销)。
// 剩下的提交后窗口在 localauth 内部 (轮换之后才复查账号状态), 以及「已提交但驱动报错」与回包丢失。
func (s *authService) Refresh(ctx context.Context, refreshToken, userAgent string) (*RefreshResult, error) {
	prep, ready, err := s.prepareRefresh(ctx, refreshToken)
	if err != nil {
		return nil, err
	}

	out, err := s.sessions.Refresh(ctx, refreshToken)
	if err != nil {
		// 预先签好的 access 从没交出去, 直接丢弃。
		return nil, refreshFailure(err)
	}

	if !ready || out.Session.ID != prep.sessionID || out.Session.UserID != prep.userID {
		// 契约上不会发生 (预查与轮换用同一组条件查同一张表); 发生了就是存储或编排出错。
		// ⛔ 不交出预先签好的 access —— 它的 sid / userId 对不上这条会话。
		// 轮换出的会话没人持有, 吊销它。
		s.devices.Discard(ctx, out.NewRefreshToken, out.Session.ID)
		slog.ErrorContext(ctx, "续期预查与轮换结果不一致",
			"session_id", out.Session.ID, "prepared", ready)
		return nil, errors.New("续期预查与轮换结果不一致")
	}

	s.backfillDeviceInfo(ctx, out.Session.ID, userAgent)

	return &RefreshResult{
		AccessToken:     prep.access.Token,
		AccessExpiresAt: prep.access.ExpiresAt,
		// ⭐ 轮换出的新 refresh。客户端【必须】用它替换旧的。
		RefreshToken:     out.NewRefreshToken,
		RefreshExpiresAt: out.Session.ExpiresAt,
	}, nil
}

// preparedRefresh 是轮换之前就备好的: 预查到的会话归属, 与按它签好的 access。
type preparedRefresh struct {
	sessionID string
	userID    string
	access    *client.SignResult
}

// prepareRefresh 在轮换之前做完续期里会失败的读库与签发 (只读, 不写库)。
//
// ready = false: 预查到的会话或账号不能续期 (没有 access 可交) —— ⛔ 不在这里拒绝, 交给轮换判定:
// 重放 / 已登出 / 过期的区分、被封账号吊销这条会话, 都只在 localauth 里有。
// 返回 error = 基础设施故障 (对外 500), 此时没写过库。
func (s *authService) prepareRefresh(ctx context.Context, refreshToken string) (prep preparedRefresh, ready bool, err error) {
	rec, found, err := s.sessionLookup.FindByHash(ctx, localauth.HashRefreshToken(refreshToken))
	if err != nil {
		return preparedRefresh{}, false, fmt.Errorf("预查会话失败: %w", err)
	}
	if !found {
		return preparedRefresh{}, false, nil
	}
	uid, err := binuuid.Parse(rec.UserID)
	if err != nil {
		return preparedRefresh{}, false, fmt.Errorf("会话里的 user_id 非法: %w", err)
	}
	// ⭐ 先读纪元、后读账号: 恰好在这时封禁的, 要么下面读到不能用, 要么令牌早于它推出来的纪元
	epochs := s.tokens.LoadEpochs(ctx, uid)
	user, err := s.userRepo.GetByID(ctx, uid)
	if err != nil && !errors.Is(err, ErrUserNotFound) {
		return preparedRefresh{}, false, fmt.Errorf("查询用户失败: %w", err)
	}
	if err != nil || !user.CanSignIn() {
		// ⭐ 不签: 这次轮换必被拒 (同一个 CanSignIn 判据), 签了也交不出去;
		// 而 auth 不可用时去签只会把本该的 401 变成 500。
		return preparedRefresh{}, false, nil
	}

	// ⭐ 轮换后会话 id 不变 —— 会话是同一条, 变的只是凭证。
	access, err := s.tokens.Sign(ctx, user, rec.ID, epochs, time.Time{})
	if err != nil {
		return preparedRefresh{}, false, err
	}
	return preparedRefresh{sessionID: rec.ID, userID: rec.UserID, access: access}, true, nil
}

// refreshFailure 把会话轮换的失败分成「令牌问题」(→ ErrInvalidRefreshToken, 对外 401) 与其它 (内部错误)。
//
// 令牌问题 = localauth 的 CodeInvalidCredentials: 令牌无效 / 过期 / 被判定重复使用 / 账号状态不允许续期
// 都是这一个码 (按类型取码, ⛔ 不比较文案)。
// ⛔ 其余一律不算令牌问题: 客户端收到 401 会清掉登录, 内部故障 (生成新令牌的随机数失败、存储故障、
// 模块将来新增的错误) 报成 401 就是把人误登出; 存储故障报成 401 还会让一次 DB 抖动
// 在监控里长得像一大批用户同时重放。
func refreshFailure(err error) error {
	if localauth.CodeOf(err) == localauth.CodeInvalidCredentials {
		return ErrInvalidRefreshToken
	}
	return fmt.Errorf("刷新会话失败: %w", err)
}

// backfillDeviceInfo 给登录时没留下设备名的会话补一次 device_info (用户 2026-10-11 裁定)。
//
// 为什么需要: 设备名只在登录建会话时写; 10-10 之前的密码登录根本不写, 而 refresh 轮换的是同一行,
// 所以老会话在登录设备页上永远是「未知设备」。库里没存原始 UA, 无法一次性迁移, 只能借下一次刷新补上。
//
// ⭐ 只补空值, ⛔ 不覆盖已有的名字: 名字一旦写下就稳定; 被盗的 refresh 也盖不掉原设备名。
// ⭐ 认不出的 UA 不写 (保持空, 由客户端按自己的语言显示「未知设备」)。
// ⚠️ 尽力而为: 失败只记 WARN, ⛔ 不让一次展示用的写入弄挂刷新。
func (s *authService) backfillDeviceInfo(ctx context.Context, sessionID, userAgent string) {
	label := deviceLabel(userAgent)
	if label == "" || s.sessionRepo == nil {
		return
	}
	id, err := strconv.ParseInt(sessionID, 10, 64)
	if err != nil {
		slog.WarnContext(ctx, "会话 id 非整数, 跳过补设备名", "session_id", sessionID)
		return
	}
	if err := s.sessionRepo.FillDeviceInfoIfEmpty(ctx, id, label); err != nil {
		slog.WarnContext(ctx, "补会话设备名失败", "err", err, "session_id", id)
	}
}
