package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"regexp"
	"strings"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// FederatedLoginInput 第三方登录的入参。
//
// 它【不包含】密码相关的任何东西 —— 这条路径上没有密码可验。
type FederatedLoginInput struct {
	// Provider 上游名, 目前只有 akasha。
	Provider string
	// Subject ⭐ 上游给的身份键 (akasha 的 pairwise sub)。唯一的认账依据。
	Subject string
	// Email 上游声称的邮箱。只会写进 users.upstream_email, 仅供展示。
	Email string
	// Name / PreferredUsername 建号时的展示名与用户名素材。
	Name              string
	PreferredUsername string
	AvatarURL         string

	// 以下三项用于登录日志与 session, 与密码登录同义。
	ClientIP   string
	DeviceInfo string
	UserAgent  string
}

// LoginWithIdentity 第三方身份 → geass 登录。
//
// # 与密码登录的关系
//
// 它替换的只有密码登录的前三步 (查用户 / 验密码 / 查状态), 后三步
// (签票 / 建 session / 记日志) 走同一个出口 (SignIns.Start) —— 两条认证路径,
// 一个出口。akasha 在 geass 眼里等价于"另一种密码登录"。
//
// # 调用前提
//
// 身份【必须已经验证过】: 调用方 (网关) 已经完成 id_token 验签、nonce 比对、
// aud/iss/exp 校验。本函数不做任何密码学验证 —— 它只回答"这个 subject 是谁"。
//
// # 不认亲
//
// identities 查不到就【直接建新账号】, 不去按邮箱找已有账号。
// 所以同一个人可能在 geass 有两个互不相通的账号 (密码的 + 第三方的),
// 这是刻意的: 自动按邮箱认亲等于把安全责任委托给上游。
func (s *authService) LoginWithIdentity(ctx context.Context, input FederatedLoginInput) (*LoginResult, error) {
	ctx = WithRequestOrigin(ctx, RequestOrigin{Address: input.ClientIP, UserAgent: input.UserAgent, DeviceInfo: input.DeviceInfo})
	signIn := func(user *model.User) (*LoginResult, error) {
		return s.signIns.Start(ctx, account.UserID(user.ID.String()), repository.SessionOrigin{})
	}

	// ① 老门客: 身份已关联
	identity, err := s.identityRepo.GetByProviderSubject(ctx, input.Provider, input.Subject)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("查询身份关联失败: %w", err)
	}
	if err == nil {
		user, err := s.loadActiveUser(ctx, identity.UserID)
		if err != nil {
			return nil, err
		}
		return signIn(user)
	}

	// ② 新面孔一律建号 (不查已有账号, 不认亲)
	//
	// ⛔ 建号【也要】过准入 —— 这条最容易漏, 而漏了准入就等于没有:
	// 攻击者不会走那条被关掉的自助注册, 会走这条。
	// 上游认证成功只证明"这个人是谁", 不回答"这个人能不能在这里有账号"。
	//
	// ⚠️ 用 UpstreamEmail 的来源 input.Email 判定, 而它是【上游的说法】,
	// 不是用户向 geass 证明过的。所以基于邮箱域名的白名单在这条路径上
	// 只与上游同样可信 —— 换句话说它信任的是 provider, 不是邮箱。
	if err := s.admission.Admit(ctx, localaccount.AdmitRequest{
		Email:    input.Email,
		Provider: input.Provider,
		Subject:  input.Subject,
	}); err != nil {
		return nil, err
	}

	username, err := s.generateFederatedUsername(ctx, input)
	if err != nil {
		return nil, err
	}
	name := input.Name
	if name == "" {
		name = username
	}
	newID, err := binuuid.New()
	if err != nil {
		return nil, fmt.Errorf("生成用户 ID 失败: %w", err)
	}
	user := &model.User{
		ID:       newID,
		Username: username,
		Kind:     model.KindThirdParty,
		// ⛔ PasswordHash 留 nil —— NULL 才表示「纯 OIDC 账号」。
		// 写空串会让它看起来「有一个空口令」, 那是两回事;
		// 而"纯 OIDC 账号不可做任何口令操作"这条约束正是靠 NULL 表达的。
		//
		// ⚠️ 这也是新模型【不再有 auth_type 列】的原因: 一个事实一个来源。
		DisplayName: name,
		// ⚠️ 邮箱写进 upstream_email 而非 email —— 后者是"用户向 geass 证明过的",
		// 而这个只是上游的说法。混进 email 列会让"找回密码"变成账号接管通道。
		UpstreamEmail: input.Email,
		AvatarURL:     input.AvatarURL,
		Status:        model.StatusActive,
		// ⭐ ⛔ 【不授予任何权限】—— 第三方登录不代表任何权力,
		// 与密码注册的新用户一样是空权限集。这不是遗漏, 见 §22.4:
		// 注册买到的是身份(一个存收藏/历史的位置), 不是权力。
	}
	identity = &model.Identity{Provider: input.Provider, Subject: input.Subject}

	// ③ 建号与建关联同一事务 —— 两步同生共死, 不留孤儿 user 行
	if err := s.identityRepo.CreateFederatedUser(ctx, user, identity); err != nil {
		// 并发首登: 另一个请求抢先建好了同一个上游身份, 我们这笔撞唯一索引整体回滚。
		// 正确行为是【复用它建好的那个账号】而不是把 500 抛给用户 ——
		// 两个请求本来就在为同一个人建号, 谁先谁后无所谓。
		//
		// 不去匹配驱动特定的错误码 (那随 MySQL/TiDB 版本漂移), 而是直接重查:
		// 撞唯一索引的一方会被数据库阻塞到先来者提交为止, 所以拿到错误的那一刻,
		// 赢家的事务 (含 identities 行) 已经提交完毕, 重查必然命中。
		if existing, qerr := s.identityRepo.GetByProviderSubject(ctx, input.Provider, input.Subject); qerr == nil {
			slog.InfoContext(ctx, "并发首登, 复用另一请求建好的账号", "provider", input.Provider, "user_id", existing.UserID)
			u, lerr := s.loadActiveUser(ctx, existing.UserID)
			if lerr != nil {
				return nil, lerr
			}
			return signIn(u)
		}
		return nil, fmt.Errorf("创建第三方账号失败: %w", err)
	}
	slog.InfoContext(ctx, "第三方建号", "provider", input.Provider, "user_id", user.ID, "username", username)

	return signIn(user)
}

// loadActiveUser 取用户并校验可用性。
func (s *authService) loadActiveUser(ctx context.Context, userID binuuid.ID) (*model.User, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		// 身份关联指向一个不存在的用户 —— 数据坏了, 不能当"新用户"处理
		// (那会给同一个上游身份建出第二个账号), 也不能往上传成「用户不存在」(404)。
		return nil, fmt.Errorf("身份关联指向的用户不存在: user_id=%s", userID)
	}
	if err != nil {
		return nil, err
	}
	// ⭐ 白名单 —— ⛔ 不要写回 `== StatusBanned`, 见 auth_service 的同名检查。
	// ⚠️ 两条登录路径必须用【同一个判据】: 只堵一条等于没堵,
	// 攻击者会走另一条。
	if !user.Status.CanLogin() {
		return nil, ErrUserBanned
	}
	return user, nil
}

var federatedUsernameCleaner = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// generateFederatedUsername 由上游素材生成一个本站可用的用户名。
//
// 素材优先级: preferred_username → 邮箱前缀 → provider_user。
// 冲突时加 4 位随机数字, 重试 3 次。
//
// 随机而非递增: 递增会泄漏"已有多少同名用户"并在并发下抢同一个后缀。
func (s *authService) generateFederatedUsername(ctx context.Context, input FederatedLoginInput) (string, error) {
	base := input.PreferredUsername
	if base == "" && input.Email != "" {
		base = strings.SplitN(input.Email, "@", 2)[0]
	}
	if base == "" {
		base = input.Name
	}
	base = federatedUsernameCleaner.ReplaceAllString(base, "")
	if len(base) > 32 {
		base = base[:32]
	}
	if base == "" {
		base = input.Provider + "_user"
	}

	taken, err := s.userRepo.ExistsByUsername(ctx, base)
	if err != nil {
		return "", err
	}
	if !taken {
		return base, nil
	}
	for range 3 {
		n, err := rand.Int(rand.Reader, big.NewInt(10000))
		if err != nil {
			return "", err
		}
		candidate := fmt.Sprintf("%s_%04d", base, n.Int64())
		taken, err := s.userRepo.ExistsByUsername(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("用户名生成冲突次数过多, 请重试登录")
}
