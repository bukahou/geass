// Package shared 提供 media 服务内部所有资源 (anime / drama / uraanime / av / album)
// 共用的横切关注点。
//
// 仅放跨资源的纯工具型代码 (URL 拼接 / 分页 helper 等), **不放业务逻辑**。
// 资源特定的业务规则保留在各自 internal/media/<resource>/ 下。
package shared

import (
	"fmt"
	"strings"
)

// URLBuilder 负责把 DB 中存储的相对路径拼接成完整可访问 URL。
//
// 设计动机:
//   - DB 只存相对路径 (如 "anime_hls/Mugen_Gacha"), 跟 CDN 域名解耦, 方便切换 CDN。
//   - 不同资源 (anime/drama 多集 vs uraanime/av 单集) 有不同 URL 规则,
//     通过 BuildMultiEpisodeURL / BuildSingleEpisodeURL 两个方法区分。
//   - 注入方式: 由 cmd/media/main.go 用 cdnBaseURL 构造, 各 service 持有同一实例。
type URLBuilder struct {
	cdnBaseURL string
}

// NewURLBuilder 构造 URLBuilder。
// cdnBaseURL 末尾的 "/" 会被去掉, 调用方传 "https://s3-static.bukahou.com" 或
// "https://s3-static.bukahou.com/" 等价。
func NewURLBuilder(cdnBaseURL string) *URLBuilder {
	return &URLBuilder{cdnBaseURL: strings.TrimRight(cdnBaseURL, "/")}
}

// BuildCoverURL 拼接封面图的完整 URL。所有 media 资源通用。
//
// 三种 coverPath 输入:
//   - 空字符串            → 返回 ""
//   - 已是 http(s):// 开头 → 原样返回 (允许外部 CDN 接入)
//   - 相对路径            → 前缀拼 cdnBaseURL, 末尾自动加 "/"
func (b *URLBuilder) BuildCoverURL(coverPath string) string {
	if coverPath == "" {
		return ""
	}
	if strings.HasPrefix(coverPath, "http://") || strings.HasPrefix(coverPath, "https://") {
		return coverPath
	}
	return b.cdnBaseURL + ensureLeadingSlash(coverPath)
}

// BuildMultiEpisodeURL 拼接"多集"型资源 (anime / drama) 的某集播放 URL。
//
// "多集"型: 每集占独立子文件夹 (e.g. anime_hls/Mugen_Gacha/01/index.m3u8)。
//
// 输出规则:
//   - hls 格式:   <cdn>/<folder>/<NN>/index.m3u8
//   - mkv 格式:   <cdn>/<folder>/<NN>.mkv
//   - 默认 mp4:   <cdn>/<folder>/<NN>.mp4
//
// 注: folder 含 "_hls/" 子字符串时也按 HLS 处理 (覆盖 DB 里 format 字段缺失的情况)。
func (b *URLBuilder) BuildMultiEpisodeURL(folder, format string, episodeNum int32) string {
	if folder == "" {
		return ""
	}
	f := normalizePath(folder)
	ep := fmt.Sprintf("%02d", episodeNum)

	if strings.EqualFold(format, "hls") || strings.Contains(f, "_hls/") {
		return b.cdnBaseURL + f + ep + "/index.m3u8"
	}
	if strings.EqualFold(format, "mkv") {
		return b.cdnBaseURL + f + ep + ".mkv"
	}
	return b.cdnBaseURL + f + ep + ".mp4"
}

// BuildSingleEpisodeURL 拼接"单集"型资源 (uraanime / av) 的播放 URL。
//
// "单集"型: 整部作品就一个文件, 文件夹下直接是 index 文件。
//
// 输出规则:
//   - hls 格式:   <cdn>/<folder>/index.m3u8
//   - mkv 格式:   <cdn>/<folder>/01.mkv
//   - 默认 mp4:   <cdn>/<folder>/01.mp4
func (b *URLBuilder) BuildSingleEpisodeURL(folder, format string) string {
	if folder == "" {
		return ""
	}
	f := normalizePath(folder)

	if strings.EqualFold(format, "hls") || strings.Contains(f, "_hls/") {
		return b.cdnBaseURL + f + "index.m3u8"
	}
	if strings.EqualFold(format, "mkv") {
		return b.cdnBaseURL + f + "01.mkv"
	}
	return b.cdnBaseURL + f + "01.mp4"
}

// BuildFolderFileURL 拼接"资源文件夹下某个文件"的完整 URL (封面以外的附属资源, 如剧照)。
//
// 与 BuildCoverURL 的区别: cover 在 DB 里存的是完整相对路径 (含文件名);
// 而附属资源 DB 只存文件夹 + 数量, 文件名由调用方按各资源自己的约定生成。
//
//	BuildFolderFileURL("/videos/video_hls/X/season01/", "stills/jp-3.jpg")
//	→ <cdn>/videos/video_hls/X/season01/stills/jp-3.jpg
func (b *URLBuilder) BuildFolderFileURL(folder, file string) string {
	if folder == "" || file == "" {
		return ""
	}
	return b.cdnBaseURL + normalizePath(folder) + strings.TrimLeft(file, "/")
}

// BuildStillURLs 按张数把剧照展开成完整 URL 列表 (顺序 = 1..count)。
//
// 各资源的剧照文件名模板不同 (av 是 "stills/jp-%d.jpg", drama 是 "stills/%d.jpg"),
// 故由调用方传入 pattern —— 唯一的变化点就是这一个参数, 拼接与边界处理共用。
// pattern 必须含且仅含一个 %d 占位符 (1-based 序号)。
//
// count <= 0 / folder 为空 / pattern 为空 → 返回**空切片而非 nil**:
// 契约层 (proto repeated → JSON array) 要稳定输出 [], 不能是 null。
func (b *URLBuilder) BuildStillURLs(folder, pattern string, count int32) []string {
	if count <= 0 || folder == "" || pattern == "" {
		return []string{}
	}
	urls := make([]string, 0, count)
	for i := int32(1); i <= count; i++ {
		urls = append(urls, b.BuildFolderFileURL(folder, fmt.Sprintf(pattern, i)))
	}
	return urls
}

// BuildFirstStillURL 第一张剧照的完整 URL (卡片的横版图); 没有剧照时返回空串。
// 与 BuildStillURLs 同一套拼接, 结果等于 BuildStillURLs(...)[0]。
func (b *URLBuilder) BuildFirstStillURL(folder, pattern string, count int32) string {
	if count <= 0 {
		return ""
	}
	if urls := b.BuildStillURLs(folder, pattern, 1); len(urls) > 0 {
		return urls[0]
	}
	return ""
}

// normalizePath 规范化路径: 确保以 "/" 开头 + 以 "/" 结尾, 便于拼接。
//
//	"anime_hls/X"   → "/anime_hls/X/"
//	"/anime_hls/X/" → "/anime_hls/X/"
//	""              → "/"
func normalizePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if !strings.HasSuffix(p, "/") {
		p = p + "/"
	}
	return p
}

// ensureLeadingSlash 仅保证前导 "/", 不动后缀 (用于 cover 路径, 后缀是 .jpg 不该加 /)。
func ensureLeadingSlash(p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return "/" + p
}
