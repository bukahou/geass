package account

import (
	"errors"
	"unicode/utf8"

	"connectrpc.com/connect"

	userv1 "github.com/bukahou/geass/gen/user/v1"
)

// 请求体里各字段最多几个字符: 与契约写的 maxLength 相同 (limits_test.go 逐个核对)。登录这一组不经过按契约校验的中间件
// (请求体里是密码与令牌, 少一处经手), 所以在这里执行。
//
// ⭐ 上限比规则宽: 密码太长、用户名不合规矩, 要由下游按规则逐条说明; 这里只挡明显不是人填的。
const (
	maxLoginName = 255
	maxEmail     = 254
	maxPassword  = 512
	maxCode      = 64
	maxLink      = 128
	maxNickname  = 128
)

type bodyField struct {
	name, value string
	limit       int
}

// withinLimits 有哪一项太长就拒绝。⛔ 只说是哪一项, 不带内容。
func withinLimits(fields ...bodyField) error {
	for _, f := range fields {
		if utf8.RuneCountInString(f.value) <= f.limit {
			continue
		}
		err := connect.NewError(connect.CodeInvalidArgument, errors.New("参数 "+f.name+" 太长"))
		if detail, detailErr := connect.NewErrorDetail(&userv1.AccountFailure{Reason: "invalid_request"}); detailErr == nil {
			err.AddDetail(detail)
		}
		return err
	}
	return nil
}
