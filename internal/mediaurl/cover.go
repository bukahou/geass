// Package mediaurl 把库里存的相对媒体路径拼成完整地址 —— 需要出图的服务 (media / admin) 共用这一条规则。
package mediaurl

import "strings"

// BuildCoverURL 拼接封面图的完整 URL。所有 media 资源通用。
//
// 三种 coverPath 输入:
//   - 空字符串            → 返回 "" (没有封面)
//   - 已是 http(s):// 开头 → 原样返回 (允许外部 CDN 接入)
//   - 相对路径            → 前缀拼 cdnBaseURL, 中间恰好一个 "/"
//
// cdnBaseURL 末尾有没有 "/" 都可以。
func BuildCoverURL(cdnBaseURL, coverPath string) string {
	if coverPath == "" {
		return ""
	}
	if strings.HasPrefix(coverPath, "http://") || strings.HasPrefix(coverPath, "https://") {
		return coverPath
	}
	return strings.TrimRight(cdnBaseURL, "/") + "/" + strings.TrimPrefix(coverPath, "/")
}
