// Package typefilter 归一化列表 RPC 的「类型过滤」入参 —— history / favorite / library 三个服务共用。
//
// 入参有两种写法 (proto 里并存, 见各 ListRequest 的注释):
//   - media_type   单个类型 (旧写法, 客户端点名查某一类)
//   - media_types  类型集合 (网关按「领域」公开 / 私密 传入, 2026-10-11 起)
//
// ⭐ 集合里本服务不存的类型【忽略】而不是报错: 网关传整个领域的类型,
// ⛔ 不必让网关知道每个服务各存哪几类 (那是第 N 份类型清单)。
// ⚠️ 只有空值语义在这里定, 合法性判据 (白名单) 由各服务传入 —— 本包不含业务。
package typefilter

import "errors"

// ErrBothGiven 单个与集合同时给 —— 语义不明确, 由调用方映射成 invalid_argument。
var ErrBothGiven = errors.New("media_type 与 media_types 不能同时指定")

// ErrInvalidSingle 单个类型不在白名单 —— 点名查一个不存在的类型是调用方的错, 照旧报错。
var ErrInvalidSingle = errors.New("media_type 不在白名单")

// Filter 归一化后的过滤条件。
type Filter struct {
	// Types 要查的类型; nil 表示不过滤 (全部类型)。
	Types []string
	// Empty 为 true 表示"给了集合但过滤后一个都不剩" —— 调用方应直接返回空页, ⛔ 不要当成"不过滤"。
	Empty bool
}

// Resolve 把 (单个, 集合) 归一成一个 Filter。valid 是该服务的类型白名单。
func Resolve(single string, set []string, valid func(string) bool) (Filter, error) {
	switch {
	case single != "" && len(set) > 0:
		return Filter{}, ErrBothGiven
	case single != "":
		if !valid(single) {
			return Filter{}, ErrInvalidSingle
		}
		return Filter{Types: []string{single}}, nil
	case len(set) > 0:
		out := make([]string, 0, len(set))
		seen := map[string]bool{}
		for _, t := range set {
			if valid(t) && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
		if len(out) == 0 {
			return Filter{Empty: true}, nil
		}
		return Filter{Types: out}, nil
	default:
		return Filter{}, nil
	}
}
