// Package password 封装密码哈希工具 (仅 BCrypt, 不兼容旧 SHA-256)。
//
// 跟 Java 旧版 PasswordUtil 的差异:
//   - 不做 SHA-256 兼容 (假设生产 DB 密码都已升级到 BCrypt)
//   - 不做 needsRehash 自动升级逻辑 (无 SHA-256 来源)
//
// # 与 pkg/localauth 的关系
//
// 校验逻辑【不在本包实现】, 而是委托给 localauth.Verifier ——
// 那里面有定时安全所需的三条性质 (唯一调用点 / 错误坍缩为 bool / 每条路径都真干活)
// 以及工作量补齐。本包若自己写一份, 就是同一条规则的两份摹本,
// 而摹本只会漂移: 改对了一处不会有任何症状提示另一处没改。
//
// 本包保留自己的错误哨兵, 是因为 api 层已经在按它们分支;
// 换句话说本包现在是一层【适配器】, 不是第二个实现。
package password

import (
	"errors"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/geass-v3/pkg/localauth"
)

// DefaultCost 是 BCrypt 工作因子 (10 = ~80ms 计算时间)。
const DefaultCost = bcrypt.DefaultCost

// MinLength 最小密码长度 (跟 Java RegisterRequest 一致)。
const MinLength = 6

// MaxLength 是 bcrypt 的硬上限, 取自 localauth —— ⛔ 不要在这里另写一个 72。
//
// 单一来源的意义: 这个数是 bcrypt 的性质, 不是我们的策略。
// 两处各写一个字面量, 哪天上游变了只会改到一处。
const MaxLength = localauth.MaxPasswordBytes

// 业务错误。
var (
	// ErrMismatch 密码不匹配 (api 层映射为 connect.CodeInvalidArgument 或 Unauthenticated)。
	ErrMismatch = errors.New("密码错误")
	// ErrTooShort 密码长度不足。
	ErrTooShort = errors.New("密码长度不足 (至少 6 个字符)")
	// ErrTooLong 密码超过 bcrypt 上限。
	//
	// ⚠️ 必须是一个【业务错误】而不是原样抛出底层错误。
	// 早先没有这条, 于是 73 字节以上的口令会让 bcrypt 报错并一路冒泡成 5xx ——
	// 而这条路径【无需任何凭据】就能从公开的注册接口触发,
	// 且专门命中使用长 passphrase 的人: 安全意识最强的用户命中率最高。
	ErrTooLong = errors.New("密码过长 (最多 72 字节)")
)

// verifier 是全包共用的校验器。
//
// 惰性构造: 它要跑一次 bcrypt (生成 dummy), 放进 init 会拖慢所有导入本包的
// 二进制的启动, 包括那些根本不校验密码的。
var verifier = sync.OnceValue(func() *localauth.Verifier {
	v, err := localauth.NewVerifier(DefaultCost)
	if err != nil {
		// cost 是编译期常量, 这里失败意味着 crypto/rand 不可用 ——
		// 那种情况下继续运行才是危险的。
		panic("初始化密码校验器失败: " + err.Error())
	}
	return v
})

// Hash BCrypt 哈希明文密码。
func Hash(plain string) (string, error) {
	if len(plain) < MinLength {
		return "", ErrTooShort
	}
	// ⚠️ 按【字节】而不是字符判断 —— bcrypt 的上限是字节。
	// 用 utf8.RuneCountInString 会让 24 个汉字 (72 字节) 之后的口令漏过去。
	if len(plain) > MaxLength {
		return "", ErrTooLong
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

// Verify 验证明文密码是否匹配 BCrypt 哈希。
//
// ⚠️ 只有两种返回: nil 或 ErrMismatch。⛔ 不再原样抛出底层错误。
//
// 早先的写法把 bcrypt 的错误直接返回, 于是【联邦账号】(DB 里 password 是空串)
// 走密码登录时得到的是 ErrHashTooShort 而非 ErrMismatchedHashAndPassword,
// 调用方的兜底分支把它打成 500 —— 一次请求即可读出「这个用户名是第三方账号」,
// 连时序分析都不需要。
//
// 而 localauth.Verifier 对非法 hash 会代换 dummy 跑满等量运算并返回 false,
// 所以这里既消除了内容泄漏, 也消除了时序泄漏。
func Verify(plain, hashed string) error {
	if verifier().Verify(hashed, plain) {
		return nil
	}
	return ErrMismatch
}
