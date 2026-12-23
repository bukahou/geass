package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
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
	ClientIP string // 发码限流的 IP 维度; 空 = 来源不可信, 只做地址维度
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
	// Register 返回新用户 + 注册口令的泄露评估 (警告放行, 必须带给前端)。
	Register(ctx context.Context, input RegisterInput) (*model.User, localauth.PasswordAdvice, error)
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

// AuthServiceConfig 是 AuthService 的运行时参数。
type AuthServiceConfig struct {
	AccessTokenTTL  time.Duration // 短 token, 默认 1h
	RefreshTokenTTL time.Duration // 长 token, 默认 30d
}

type authService struct {
	sessions *localauth.SessionGuard
	// sessionLookup 是续期预查用的只读口, 与 sessions 背后是同一个存储。
	sessionLookup SessionLookup
	permRepo      repository.PermissionRepository
	cfg           AuthServiceConfig
	userRepo      repository.UserRepository
	identityRepo  repository.IdentityRepository
	sessionRepo   repository.SessionRepository
	loginRepo     repository.LoginRepository
	authClient    client.AuthClient
	// registration 编排「发码 → 验码 → 建号」(批次四 ③, 进模块)。
	registration *localauth.RegistrationGuard

	// admission 是【两条建号入口共用】的准入层: 自助注册与联邦 JIT 建号都过它。
	//
	// ⚠️ 它在 user 服务而【不在 gateway】—— 准入是领域规则, 按项目约定
	// gateway 只做流量编排。放这里还有一个更实在的好处:
	// 两条入口在这一层汇合, 所以 gateway 没有任何绕过它的路径。
	admission localauth.Admission

	// guard 是登录守卫: IP/账号两维退避 + 定时安全的口令校验。
	// ⚠️ bcrypt 的调用点在它内部, 本文件不直接做口令哈希与校验。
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
	registration *localauth.RegistrationGuard,
	permRepo repository.PermissionRepository,
	admission localauth.Admission,
	guard *localauth.Guard,
	sessions *localauth.SessionGuard,
	sessionLookup SessionLookup,
) (AuthService, error) {
	if cfg.AccessTokenTTL <= 0 {
		cfg.AccessTokenTTL = time.Hour
	}
	if cfg.RefreshTokenTTL <= 0 {
		// ⚠️ 改这个默认值必须同时改 internal/user/register.go 的 refreshTTLOrDefault
		cfg.RefreshTokenTTL = 30 * 24 * time.Hour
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
	// ⛔ 会话守卫同样没有安全的隐含默认值 —— 缺它就没有轮换、没有重放检测,
	// 而那两条正是批次二的全部内容。
	if sessions == nil {
		return nil, errors.New("必须显式传入 *localauth.SessionGuard")
	}
	// ⛔ 缺它续期就做不了预查 —— 只能退回「先轮换、后签发」, 签发失败时旧 refresh 已作废。
	if sessionLookup == nil {
		return nil, errors.New("必须显式传入 SessionLookup (续期预查)")
	}

	return &authService{
		cfg:           cfg,
		userRepo:      userRepo,
		identityRepo:  identityRepo,
		sessionRepo:   sessionRepo,
		loginRepo:     loginRepo,
		authClient:    authClient,
		registration:  registration,
		permRepo:      permRepo,
		admission:     admission,
		guard:         guard,
		sessions:      sessions,
		sessionLookup: sessionLookup,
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
		if errors.Is(err, ErrUserNotFound) {
			// ⚠️ 查不到返回 found=false 而【不是】错误 —— 那是正常业务路径。
			// 并入错误会让一次数据库故障在监控里长得跟"所有人都输错密码"一样。
			return "", false, nil
		}
		if err != nil {
			return "", false, err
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

	// 3. 检查状态 —— ⭐ 白名单: 只有 active 能登录。
	//
	// ⚠️⚠️ ⛔ 不要写回 `user.Status == model.StatusBanned`。
	// 那是黑名单, 而黑名单的失效方式是【安静的】: 2026-09-05 实测,
	// status=0 (inactive) 的账号可以照常登录, 拿到 token 后
	// /api/user/info 与 /api/history/list 全部可用 —— 因为网关只对
	// 受限前缀现查权限, 普通已登录端点根本不会复查状态。
	// 也就是说"停用"这个状态当时【只影响刷新, 不影响重新登录】。
	//
	// ⭐ CanLogin 是白名单, 将来新增任何状态都默认【不能】登录,
	// 要放行必须显式去改它 —— 这正是 model.Status 那段注释的意思。
	if !user.Status.CanLogin() {
		s.recordLoginAttempt(ctx, user.ID, input, model.LoginStatusFailed, "账号状态不允许登录: "+user.Status.String())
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
	// ⭐ 会话由守卫建 —— token 生成、哈希、落库都在模块里,
	// ⛔ 明文只在返回值里出现一次, 本函数之外不再存在。
	refreshToken, sessionRec, err := s.sessions.Issue(ctx, localauth.SessionRecord{
		UserID: user.ID.String(),
		// ⭐ 可读名称 ("Chrome · macOS"), 由 UA 解析 —— 见 device_label.go
		DeviceInfo: sessionDeviceInfo(input.UserAgent, input.DeviceInfo),
		// ⚠️ 解析后的可信 IP (CF-Connecting-IP), ⛔ 不是 XFF 整条链。
		ClientIP: input.ClientIP,
	})
	if err != nil {
		return nil, fmt.Errorf("创建 session 失败: %w", err)
	}
	refreshExpiresAt := sessionRec.ExpiresAt

	claims := map[string]any{
		// ⚠️ 字符串而不是数字。数字 claim 经 JSON 反序列化会变成 float64,
		// 只能精确表示到 2^53 —— UUID 改字符串之后这个隐患结构性消失。
		"userId":   user.ID.String(),
		"username": user.Username,
		// ⭐ sid = 这张 access token 所属的会话 id。
		//
		// 它让「当前会话是哪条」可以从 token 本身判定, ⛔ 而不必让客户端
		// 把 refresh 明文传上来 —— 后者是把长期凭证塞进一个只需要读的请求。
		// (OIDC 也用这个 claim 名。)
		"sid": sessionRec.ID,
		// ⛔ 【没有】权限字段, 这是刻意的 (cross-exam §22.4 决定④):
		// 权限进 token 就必然要求"权限变更时吊销全部会话", 否则撤权要等到
		// token 过期才生效。不放进来, 那整条要求就不存在, 改权限即时生效。
		// ⚠️ 谁要把权限塞回 JWT, 必须同时把吊销链路加回来 —— 这两件事绑定。
	}
	signResult, err := s.authClient.Sign(ctx, claims, s.cfg.AccessTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("签发 access_token 失败: %w", err)
	}

	s.recordLoginAttempt(ctx, user.ID, input, model.LoginStatusSuccess, "")
	if err := s.userRepo.UpdateLastLogin(ctx, user.ID); err != nil {
		// ⚠️ 非关键路径: 失败不阻塞登录。⛔ 但【必须记】——
		//
		// 这里原本是 `_ = err`, 也就是"仅记日志"这句注释描述的事情根本没发生。
		// 于是 2026-09-05 的 login_count 缺陷(每次登录都 1054, last_login_at
		// 从此不再更新)【完全没有症状】, 只在 GORM 自己的 stderr 里刷了一整天。
		//
		// ⭐ "非关键" 说的是不该阻塞请求, 不是不该被看见。
		// 一个持续失败的非关键路径, 与一个偶发失败的非关键路径,
		// 是完全不同的两件事 —— 而不记日志就分不出来。
		slog.WarnContext(ctx, "更新最后登录时间失败", "err", err, "user_id", user.ID.String())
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
		DeviceInfo:    sessionDeviceInfo(input.UserAgent, input.DeviceInfo),
		LoginStatus:   status,
		FailureReason: failureReason,
	}
	// 写不进只丢这一条登录记录, 不影响登录本身; 但要留痕
	if err := s.loginRepo.Insert(ctx, rec); err != nil {
		slog.WarnContext(ctx, "登录记录写入失败", "user_id", userID.String(), "login_status", status, "err", err)
	}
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
		// 轮换出的会话没人持有, 吊销它 (⭐ 脱离取消的 ctx: 调用方走了, 清理也得做完)。
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if lerr := s.sessions.Logout(cleanupCtx, out.NewRefreshToken); lerr != nil {
			slog.WarnContext(ctx, "吊销对不上的会话失败", "session_id", out.Session.ID, "err", lerr)
		}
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
	user, err := s.userRepo.GetByID(ctx, uid)
	if err != nil && !errors.Is(err, ErrUserNotFound) {
		return preparedRefresh{}, false, fmt.Errorf("查询用户失败: %w", err)
	}
	if err != nil || !user.Status.CanLogin() {
		// ⭐ 不签: 这次轮换必被拒 (同一个 CanLogin 判据), 签了也交不出去;
		// 而 auth 不可用时去签只会把本该的 401 变成 500。
		return preparedRefresh{}, false, nil
	}

	claims := map[string]any{
		"userId":   user.ID.String(),
		"username": user.Username,
		// ⭐ 轮换后 sid 不变 —— 会话是同一条, 变的只是凭证。
		"sid": rec.ID,
	}
	access, err := s.signWithRetry(ctx, claims)
	if err != nil {
		return preparedRefresh{}, false, fmt.Errorf("签发 access_token 失败: %w", err)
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

// signRetryDelays 是签发失败后、下一次尝试前的等待 —— 共 len+1 次尝试。
//
// ⭐ 为什么值得重试: auth 有 2 个以上副本, 典型的失败是滚动发布 / 驱逐时连到了正在退出的那个 Pod
// (connection refused, 立即失败), 下一次大概率落到健康的副本上。
// ⚠️ 每次尝试另有 signAttemptTimeout 封顶 —— 不封的话会继承 client 的 10s 超时,
// 一个挂住的 auth 会让续期请求等上半分钟。
var signRetryDelays = []time.Duration{100 * time.Millisecond, 300 * time.Millisecond}

const signAttemptTimeout = 1500 * time.Millisecond

// signWithRetry 签发 access token, 对短暂故障做有界重试 (最坏约 5 秒)。调用方取消则立即停止。
func (s *authService) signWithRetry(ctx context.Context, claims map[string]any) (*client.SignResult, error) {
	for attempt := 0; ; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, signAttemptTimeout)
		res, err := s.authClient.Sign(attemptCtx, claims, s.cfg.AccessTokenTTL)
		cancel()
		if err == nil {
			return res, nil
		}
		if attempt >= len(signRetryDelays) || ctx.Err() != nil {
			return nil, err
		}
		slog.WarnContext(ctx, "签发 access_token 失败, 重试", "attempt", attempt+1, "err", err)
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(signRetryDelays[attempt]):
		}
	}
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
