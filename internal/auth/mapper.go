package auth

import (
	"google.golang.org/protobuf/types/known/structpb"
)

// claimsToProto 把 Go map[string]any → proto.Struct。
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

// claimsFromProto 把 proto.Struct → Go map[string]any。
// nil 输入返 nil (调用方按需处理空 claims)。
func claimsFromProto(s *structpb.Struct) map[string]any {
	if s == nil {
		return nil
	}
	return s.AsMap()
}
