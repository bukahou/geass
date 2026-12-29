package identitykernel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/i18n"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
	"github.com/bukahou/akasha/pkg/idp/localaccount/sqlstore"

	"github.com/bukahou/geass/internal/user/service"
)

const (
	// operatorName 信的署名
	operatorName = "Geass"
	// defaultLocale 浏览器没说语言、或说的语言都不支持时, 信用哪种
	defaultLocale = "zh-CN"
	// hashConcurrency 同时算几个口令: 一次约 19 MiB、占满一个核几十毫秒。Pod 的内存限额要按它留 (见部署配置)
	hashConcurrency = 2
	// reauthWindow 改邮箱、管理员建号与发设定码, 要求这条会话在多久之内认证过
	reauthWindow = 10 * time.Minute

	// deviceKeyLabel 从根密钥派生设备凭据的密钥时用的用途标签。⚠️ 改它等于换密钥: 登录过的设备都要重新登录一次才又认得
	deviceKeyLabel = "devices"
	// recoveryPath 网页「设新密码」的地址, 后面接信里的随机串
	recoveryPath = "/recovery#token="
)

// LocalStore 本地账号的用户表 (repository.LocalAccountStore)。⛔ 只能看得见本地账号。
type LocalStore interface {
	localaccount.UserReader
	localaccount.IdentifierStore
	localaccount.LocalUserCreator
	localaccount.PasswordStore
}

// LocalConfig 本地账号入口要的配置。
type LocalConfig struct {
	Store LocalStore
	// DB 放内核自带的表: 登录失败与发码的计数、验证码、流程状态
	DB *sql.DB
	// Revoker 踢会话 (会话归本应用管, 两种账号同一套)
	Revoker localaccount.SessionRevoker
	// Epochs 吊销纪元; nil = 没启用, 改口令之后已签出的访问令牌要等到期
	Epochs localaccount.EpochStore
	// Messages 发信; MailContact 信里「不是你做的请联系」的邮箱, 空 = 不写具体地址
	Messages    localaccount.MessageSender
	MailContact string
	// MailHourlyLimit 注册与换邮箱每小时全站最多寄几封, 必须大于 0 (找回与改密码另有自己的, 见 mailQuota)。被拒的人看到「太频繁, 稍后再试」
	MailHourlyLimit int
	// Admission 谁能注册, 与第三方首次登录是同一份
	Admission Admission
	// CodeKey 验证码的 HMAC 密钥, 至少 16 字节
	CodeKey []byte
	// RootSecret 登录相关密钥的根, 与第三方登录同一把; 这里用它派生设备凭据的密钥。空 = 不给登录过的设备发凭据 (内核启动时记 WARN)
	RootSecret string
	// FrontendBaseURL 找回信里的链接指向哪个网站; 空 = 信里只放验证码。⛔ 只取自配置, 不取自请求的 Host: 那是申请的人随便写的
	FrontendBaseURL string
	// Breach 泄露口令检查; nil = 不查
	Breach localaccount.BreachChecker
	Events audit.Observer
}

// LocalAccounts 装配好的本地账号入口, 与它用的计数存储 (后台解锁来源时直接清它)。
type LocalAccounts struct {
	*localaccount.Accounts
	Counters localaccount.CounterStore
}

// NewLocalAccounts 校验配置并装配, 不访问网络、不读写数据库 (表建没建由 CheckLocalSchema 核对)。
//
// ⛔ 不给内核会话那一块 (Sessions): 它只认本地账号, 而本应用两种账号共用一套会话。
func NewLocalAccounts(cfg LocalConfig) (*LocalAccounts, error) {
	if cfg.Store == nil || cfg.Revoker == nil || cfg.Messages == nil || cfg.Admission.policy == nil {
		return nil, errors.New("本地账号缺少用户表、踢会话的、发信的或准入")
	}
	if cfg.MailHourlyLimit <= 0 { // ⛔ 0 与负数在内核里是「用它的缺省」与「不限」
		return nil, fmt.Errorf("注册与换邮箱每小时全站最多寄几封 (%d) 必须大于 0", cfg.MailHourlyLimit)
	}
	store, err := sqlstore.NewStore(cfg.DB, sqlstore.MySQL)
	if err != nil {
		return nil, fmt.Errorf("装配本地账号的短期状态: %w", err)
	}
	languages, err := i18n.NewBundle(defaultLocale)
	if err != nil {
		return nil, fmt.Errorf("装配信的语言: %w", err)
	}
	templates, err := messages.DefaultCatalog(messages.CatalogOptions{
		Operator: i18n.Operator{Name: operatorName, ContactEmail: cfg.MailContact}, DefaultLocale: defaultLocale,
	})
	if err != nil {
		return nil, fmt.Errorf("装配信件模板: %w", err)
	}
	keys := localaccount.KeyRing{Codes: localaccount.KeySet{Current: cfg.CodeKey}}
	if cfg.RootSecret != "" {
		if keys.Devices.Current, err = localaccount.DeriveKey([]byte(cfg.RootSecret), deviceKeyLabel); err != nil {
			return nil, fmt.Errorf("派生设备凭据的密钥: %w", err)
		}
	}
	quota := mailQuota{CounterStore: store, openLimit: cfg.MailHourlyLimit}
	accounts, err := localaccount.NewAccounts(localaccount.Config{
		Users: cfg.Store, Identifiers: cfg.Store, Creator: cfg.Store, Passwords: cfg.Store,
		// 都放数据库: 放 Redis 的话它会淘汰数据, 锁定与验证码会无声无息地消失
		Flows: store, LoginCounters: store, SendCounters: quota, Codes: store, LongCodes: store,
		Revoker: cfg.Revoker, Epochs: cfg.Epochs,
		Messages: cfg.Messages, Templates: templates, DefaultLocale: defaultLocale,
		Policy:    localPolicy(cfg.Admission.registration(), cfg.Breach, quota.kernelLimit()),
		Admission: cfg.Admission.policy, Keys: keys, RecoveryLink: recoveryLink(cfg.FrontendBaseURL),
		SourceKey: func(ctx context.Context) string { return service.RequestOriginFrom(ctx).SourceKey() },
		Locale: func(ctx context.Context) string {
			return languages.Negotiate("", service.RequestOriginFrom(ctx).AcceptLanguage).Tag()
		},
		Events: cfg.Events,
	})
	if err != nil {
		return nil, fmt.Errorf("装配本地账号: %w", err)
	}
	return &LocalAccounts{Accounts: accounts, Counters: store}, nil
}

// recoveryLink 找回信里的链接。随机串放在 # 后面: 浏览器不把它发给服务器, 访问日志里就不会有。没配前端地址时不放链接。
func recoveryLink(frontendBaseURL string) func(localaccount.RecoveryLinkToken) string {
	if frontendBaseURL == "" {
		return nil
	}
	return func(token localaccount.RecoveryLinkToken) string {
		return frontendBaseURL + recoveryPath + string(token)
	}
}

// localPolicy 没写的都用内核的缺省 (账号连错 10 次、来源合计 50 次之后锁住, 口令对了也不放行; 口令 8–128 位)。
// 发信: 每个地址、每个来源的上限也是缺省的, 只另给全站合计 (三份各有各的, 见 mailQuota) —— 换着地址与来源发时, 只有它拦得住。
func localPolicy(registration localaccount.RegistrationMode, breach localaccount.BreachChecker, mailHourlyLimit int) localaccount.Policy {
	return localaccount.Policy{
		Identifiers:      []localaccount.IdentifierKind{localaccount.IdentifierUsername, localaccount.IdentifierEmail},
		UsernameRequired: true,
		Registration:     registration,
		Password:         localaccount.PasswordPolicy{Breach: breach, HashConcurrency: hashConcurrency}, // 命中泄露库只警告, 不拒绝
		Send:             localaccount.SendPolicy{Global: localaccount.SendWindow{Limit: mailHourlyLimit, Window: time.Hour}},
		ReauthWindow:     reauthWindow,
	}
}

// CheckLocalSchema 核对内核的表建好了、版本够: 不够就不该启动, 否则要到有人登录时才报错。
func CheckLocalSchema(ctx context.Context, db *sql.DB) error {
	if err := sqlstore.CheckSchema(ctx, db, sqlstore.MySQL); err != nil {
		return fmt.Errorf("身份内核的表没建好 (见 internal/user/identity_kernel_schema.sql): %w", err)
	}
	return nil
}
