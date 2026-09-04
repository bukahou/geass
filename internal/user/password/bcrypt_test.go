package password

import (
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// TestHash_长度边界
//
// ⭐ 上限那两条是本次修复的对象: 早先没有上限判断, 73 字节起 bcrypt 报错
// 并一路冒泡成 5xx —— 而这条路径从【公开的注册接口】无需任何凭据即可触发。
func TestHash_长度边界(t *testing.T) {
	cases := []struct {
		name  string
		plain string
		want  error
	}{
		{"太短", strings.Repeat("a", MinLength-1), ErrTooShort},
		{"下限刚好", strings.Repeat("a", MinLength), nil},
		{"72 字节刚好", strings.Repeat("a", 72), nil},
		{"73 字节超限", strings.Repeat("a", 73), ErrTooLong},
		{"61 字节的 passphrase 在限内", "correct horse battery staple correct horse battery staple xyz", nil},
		// ⚠️ 按【字节】而非字符: 24 个汉字 = 72 字节 (刚好), 25 个 = 75 字节 (超限)。
		// 用 utf8.RuneCountInString 判断的话第二条会漏过去并变成 5xx。
		{"24 个汉字 = 72 字节", strings.Repeat("密", 24), nil},
		{"25 个汉字 = 75 字节", strings.Repeat("密", 25), ErrTooLong},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, err := Hash(c.plain)
			if !errors.Is(err, c.want) {
				t.Fatalf("Hash(%d 字节) 返回 %v, 期望 %v", len(c.plain), err, c.want)
			}
			if c.want != nil {
				return
			}
			if h == "" {
				t.Fatal("成功时应当返回非空 hash")
			}
			if err := Verify(c.plain, h); err != nil {
				t.Errorf("刚哈希出来的口令校验不过: %v", err)
			}
		})
	}
}

// ⭐ TestHash_超限不得原样抛出底层错误
//
// 判据不是「返回了错误」而是「返回的是【我们的】业务错误」——
// 前者原样抛出 bcrypt.ErrPasswordTooLong 也满足, 而那正是变成 5xx 的原因:
// api 层按业务哨兵分支, 认不出的一律落进 internalErr 兜底。
func TestHash_超限不得原样抛出底层错误(t *testing.T) {
	_, err := Hash(strings.Repeat("a", 100))
	if err == nil {
		t.Fatal("超限应当报错")
	}
	if !errors.Is(err, ErrTooLong) {
		t.Fatalf("得到 %v, 期望 ErrTooLong —— 认不出的错误会被 api 层打成 5xx", err)
	}
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		t.Fatal("原样抛出了 bcrypt 的错误")
	}
}

// ⭐ TestVerify_联邦账号不得冒泡成非凭据错误
//
// 联邦账号 (走 akasha 第三方登录建的号) 在 DB 里 password 是空串。
// 早先 Verify 把 bcrypt 的错误原样返回, 空 hash 得到的是 ErrHashTooShort
// 而非 ErrMismatchedHashAndPassword, 于是调用方兜底打成 500 ——
// 【一次请求】即可读出「这个用户名是第三方账号」, 连时序分析都不需要。
func TestVerify_联邦账号不得冒泡成非凭据错误(t *testing.T) {
	for _, stored := range []string{"", "not-a-hash", "$2a$99$broken"} {
		err := Verify("anything", stored)
		if !errors.Is(err, ErrMismatch) {
			t.Fatalf("stored=%q 时返回 %v, 期望 ErrMismatch —— "+
				"任何其它错误都会被 api 层打成 5xx, 成为一次请求即可读出的账号类型预言机",
				stored, err)
		}
	}
}

// ⭐ TestVerify_没有时序预言机
//
// 三条路径必须都真的跑了一次 bcrypt:
//   - 正常账号密码错
//   - 联邦账号 (空 hash)
//   - 用户不存在 (调用方传空串)
//
// ⚠️ 下界取【绝对值】, ⛔ 不得取自被检查路径中的任何一条 ——
// 若基准来自路径之一, 那条路径退化时基准跟着退化, 三条会一起「通过」。
// 缺陷态是 20ns 量级, 与 5ms 之间隔着五个数量级, 没有需要调参的灰区。
func TestVerify_没有时序预言机(t *testing.T) {
	const 绝对下界 = 5 * time.Millisecond

	real, err := bcrypt.GenerateFromPassword([]byte("right"), DefaultCost)
	if err != nil {
		t.Fatal(err)
	}

	paths := map[string]string{
		"正常账号但密码错":     string(real),
		"联邦账号(空 hash)": "",
		"用户不存在(空串)":    "",
		"hash 损坏":      "not-a-bcrypt-hash",
	}

	for name, stored := range paths {
		start := time.Now()
		_ = Verify("wrong-guess", stored)
		elapsed := time.Since(start)
		t.Logf("%-18s %v", name, elapsed)
		if elapsed < 绝对下界 {
			t.Errorf("路径 %q 耗时 %v < 绝对下界 %v —— 该路径没跑 bcrypt, "+
				"「返回得快」就标识出了这类账号", name, elapsed, 绝对下界)
		}
	}
}

// TestVerify_正确口令仍然放行 —— 防止上面那些拒绝把正常登录也拦了。
func TestVerify_正确口令仍然放行(t *testing.T) {
	h, err := Hash("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify("correct-horse", h); err != nil {
		t.Fatalf("正确口令被拒: %v", err)
	}
	if err := Verify("wrong-horse", h); !errors.Is(err, ErrMismatch) {
		t.Fatalf("错误口令应当返回 ErrMismatch, 得到 %v", err)
	}
}

// ⭐ TestMaxLength_必须与 localauth 同源
//
// 72 是 bcrypt 的性质, 不是我们的策略。两处各写一个字面量的话,
// 哪天上游变了只会改到一处, 而这种漂移没有症状。
func TestMaxLength_必须与localauth同源(t *testing.T) {
	// 直接验行为: 72 字节过, 73 字节不过 —— 不管常量写在哪。
	if _, err := Hash(strings.Repeat("a", 72)); err != nil {
		t.Errorf("72 字节应当通过, 得到 %v", err)
	}
	if _, err := Hash(strings.Repeat("a", 73)); !errors.Is(err, ErrTooLong) {
		t.Errorf("73 字节应当是 ErrTooLong, 得到 %v", err)
	}
	if MaxLength != 72 {
		t.Errorf("MaxLength = %d, 期望 72", MaxLength)
	}
}
