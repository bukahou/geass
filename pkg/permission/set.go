package permission

import "strings"

// Set 一个人的权限集合。只做判断, 不做任何 I/O: 从哪里读 (数据库 / 缓存 / 请求头) 由调用方决定。
//
// ⚠️ 空集是正常状态 (普通注册用户), 不是错误、也不是「还没加载」。
// 「没有权限」与「没读到」要由调用方的错误返回值区分, ⛔ 不靠集合是不是空的来推断。
type Set map[string]struct{}

// NewSet 从权限值列表构造。
func NewSet(values []string) Set {
	s := make(Set, len(values))
	for _, v := range values {
		s[v] = struct{}{}
	}
	return s
}

// ParseList 从逗号分隔的列表构造 (网关注入给下游的权限头就是这个格式); 空串与空项忽略, 得到空集 = 没有任何权限。
func ParseList(raw string) Set {
	s := Set{}
	for _, v := range strings.Split(raw, ",") {
		if v = strings.TrimSpace(v); v != "" {
			s[v] = struct{}{}
		}
	}
	return s
}

// Has 有没有这项权限 —— 全仓的判断都走这里。
//
// ⛔ 只支持精确匹配与单个 `*`, 不做 `content:*` 这类部分通配:
// 前缀匹配器要正确处理分隔符边界、空段、转义, 每一个疏漏都是一次越权; 精确匹配没有边界可言。
// 需要「某资源的全部动作」时授予多条精确权限, 授予是可审计的写操作。
func (s Set) Has(value string) bool {
	if _, ok := s[All]; ok {
		return true
	}
	_, ok := s[value]
	return ok
}
