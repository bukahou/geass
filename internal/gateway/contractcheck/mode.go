package contractcheck

import "fmt"

// Mode 决定不合契约的请求怎么处理。零值不是合法的取值, 只能经 UnmarshalText (配置解析) 或下面的常量得到。
type Mode string

const (
	// ModeOff 不校验
	ModeOff Mode = "off"
	// ModeLog 照常处理, 只留日志
	ModeLog Mode = "log"
	// ModeEnforce 留日志并回 400
	ModeEnforce Mode = "enforce"
)

// UnmarshalText 供配置库解析环境变量: 不认识的写法报错, ⛔ 不静默取某一档。
func (m *Mode) UnmarshalText(text []byte) error {
	switch v := Mode(text); v {
	case ModeOff, ModeLog, ModeEnforce:
		*m = v
		return nil
	default:
		return fmt.Errorf("%q 不是合法的取值, 只能是 off / log / enforce", text)
	}
}
