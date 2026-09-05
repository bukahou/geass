// Package binuuid 提供以 BINARY(16) 存储、以字符串传输的 UUID 类型。
//
// # 为什么需要它（⛔ 不能直接用 google/uuid.UUID）
//
// `uuid.UUID` 自带的 `Value()` 返回的是**36 字符的字符串**（实测确认），
// 直接拿它对着 `BINARY(16)` 列用，写进去的会是字符串而不是 16 字节 ——
// 而 MySQL 不会报错，它会截断或按字符集转换。⚠️ 无症状。
//
// # 存储与传输刻意不同
//
//	存储  BINARY(16)   —— 省一半空间, 索引友好 (UUIDv7 时间有序, 无 v4 的页分裂)
//	传输  字符串        —— 日志可直接 grep, 前端不必解码, JSON 里人眼可读
//
// 这个不对称是【有意的】: 存储形态是存储层的决定, ⛔ 不该外泄到契约层。
//
// # 为什么放 pkg/ 而不是某个 internal/
//
// user / history / favorite 三个服务都需要它（7 个 model 文件），
// 触发了「复制 3 次必抽象」。⛔ 但它不叫 pkg/userid ——
// 那会让一个纯编码工具声称自己知道什么是「用户」。它只知道 UUID 与字节。
package binuuid

import (
	"database/sql/driver"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// ID 是一个以 BINARY(16) 落库、以字符串传输的 UUID。
type ID uuid.UUID

// Nil 是零值。⛔ 它不是一个合法的标识符, 见 Value。
var Nil = ID(uuid.Nil)

// New 生成一个 UUIDv7 (RFC 9562)。
//
// ⭐ v7 而非 v4: v7 前 48 位是毫秒时间戳, 因此【时间有序】——
// 主键有序意味着 B+ 树顺序追加, 而 v4 的随机主键会造成页分裂与索引膨胀。
// 在 TiDB 上还有一层理由: 用户明确指出「tidb 跳号严重」, 自增主键不可用。
func New() (ID, error) {
	u, err := uuid.NewV7()
	if err != nil {
		return Nil, fmt.Errorf("生成 UUIDv7 失败: %w", err)
	}
	return ID(u), nil
}

// MustNew 供测试与启动期使用。⛔ 不要用在请求路径上。
func MustNew() ID {
	id, err := New()
	if err != nil {
		panic(err)
	}
	return id
}

// Parse 从字符串解析 (接受标准 36 字符带连字符形式)。
func Parse(s string) (ID, error) {
	u, err := uuid.Parse(s)
	if err != nil {
		return Nil, fmt.Errorf("解析 UUID %q 失败: %w", s, err)
	}
	return ID(u), nil
}

// String 返回标准 36 字符形式。
func (id ID) String() string { return uuid.UUID(id).String() }

// IsZero 报告是否为零值。
func (id ID) IsZero() bool { return uuid.UUID(id) == uuid.Nil }

// Value 实现 driver.Valuer —— 写库时是【16 字节】。
//
// ⛔ 零值被拒绝而不是写成 16 个 0x00。
//
// 理由与 users.status 的「0=inactive 而非 active」是【同一个失效形状】:
// 都是「默认值恰好等于一个合法的东西」。一个漏赋值的 bug 若能写进
// 全零的 user_id, 那一行会安静地存在、被查到、被关联 —— 而全零 UUID
// 不属于任何人。让它在写入时就炸掉, 比事后从数据里找出来便宜得多。
func (id ID) Value() (driver.Value, error) {
	if id.IsZero() {
		return nil, errors.New("拒绝写入零值 UUID —— 它不属于任何用户, 多半是漏赋值")
	}
	b, err := uuid.UUID(id).MarshalBinary()
	if err != nil {
		return nil, err
	}
	return b, nil
}

// Scan 实现 sql.Scanner —— 只接受 16 字节。
//
// ⛔ 刻意【不】接受 36 字符字符串形式。
//
// 宽容地两种都收, 会让「列类型被误建成 VARCHAR(36)」这件事悄悄地正常工作,
// 而那正是本包存在的理由所要防的漂移。严格拒绝让配错在第一次读取时就可见。
func (id *ID) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*id = Nil
		return nil
	case []byte:
		if len(v) != 16 {
			return fmt.Errorf("UUID 列应当是 BINARY(16), 实际读到 %d 字节 "+
				"—— 检查列类型是不是被建成了 VARCHAR", len(v))
		}
		var u uuid.UUID
		if err := u.UnmarshalBinary(v); err != nil {
			return fmt.Errorf("解析 16 字节 UUID 失败: %w", err)
		}
		*id = ID(u)
		return nil
	default:
		return fmt.Errorf("无法把 %T 扫描成 UUID —— 期望 BINARY(16) 的 []byte", src)
	}
}

// MarshalText / UnmarshalText 让它在 JSON 里是字符串而不是 base64 数组。
func (id ID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }

func (id *ID) UnmarshalText(b []byte) error {
	parsed, err := Parse(string(b))
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}
