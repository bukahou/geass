package auth

import (
	"google.golang.org/protobuf/types/known/structpb"
)

// claimsToProto 把令牌里的全部 claims 转成旧格式 (proto.Struct), 给还没换新的调用方读。
//
// structpb.NewStruct 自动把 Go any 转 protobuf 兼容类型:
//   - int64 / float64 → Number
//   - string → String
//   - bool → Bool
//   - nil → Null
//   - map → Struct (递归)
//   - slice → List (递归)
//
// 失败场景: 含不支持的类型 (如 time.Time, struct), 直接返 nil + err。
func claimsToProto(claims map[string]any) (*structpb.Struct, error) {
	return structpb.NewStruct(claims)
}
