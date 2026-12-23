package shared

import (
	"fmt"
	"unicode/utf8"

	"connectrpc.com/connect"
)

// KeywordMaxLength 搜索关键词最多几个字 (按字符数, 与 OpenAPI 的 maxLength 同一算法)。
//
// 每个带关键词的入口 (v1 与 v2) 在调下游之前都过 CheckKeywordLength。
// 取 200: 比片库里最长的标题宽, 整条标题粘贴进来仍搜得到。
// ⚠️ 两份契约 (api/openapi) 里写的是同一个数, 有测试对着。
const KeywordMaxLength = 200

// CheckKeywordLength 关键词超长返回 invalid_argument (对外 400), 文案直接给用户看。
func CheckKeywordLength(keyword string) error {
	if utf8.RuneCountInString(keyword) > KeywordMaxLength {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("搜索词太长, 最多 %d 个字", KeywordMaxLength))
	}
	return nil
}
