// Package mediatitle 决定动画 / 剧集 / 电影 / AV 的【显示标题】—— 各处列表卡片与「我的」里的卡共用这一处。
//
// 网关的 MediaCard 映射与个人层服务 (history / favorite / diary) 的作品补全各取一次标题;
// 两处各写一条回落规则时, 同一部作品在浏览与历史里会显示成两个名字。
//
// 规则: 中文名优先, 没有再回落 —— 动画 中文 → 日文 → 英文; 剧集、电影 中文 → 原名。
// AV 是「番号 标题」, 两者缺一时只用有的那个 (不留多余空格)。
// ⚠️ 不是「取第一个非空」: 回落顺序是固定的, 字段顺序变了也不能跟着变。
package mediatitle

import (
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
)

// Anime 动画的显示标题: 中文 → 日文 → 英文。三者都空时返回空串。
func Anime(a *animev1.Anime) string {
	return firstNonEmpty(a.GetTitleCn(), a.GetTitleJp(), a.GetTitleEn())
}

// Drama 剧集的显示标题: 中文 → 原名。
func Drama(d *dramav1.Drama) string {
	return firstNonEmpty(d.GetTitleCn(), d.GetTitleOriginal())
}

// Movie 电影的显示标题: 中文 → 原名。
func Movie(m *moviev1.Movie) string {
	return firstNonEmpty(m.GetTitleCn(), m.GetTitleOriginal())
}

// firstNonEmpty 按参数顺序取第一个非空串 (顺序就是回落顺序, 由调用方写死)。
// AV 的显示标题: 「番号 标题」; 只有其一时就是那一个, 都空时返回空串。
func AV(a *avv1.AV) string {
	code, title := a.GetCode(), a.GetTitle()
	switch {
	case code == "":
		return title
	case title == "":
		return code
	default:
		return code + " " + title
	}
}

func firstNonEmpty(candidates ...string) string {
	for _, s := range candidates {
		if s != "" {
			return s
		}
	}
	return ""
}
