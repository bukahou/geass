package detail

import (
	albumv1 "github.com/bukahou/geass/gen/media/album/v1"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// 分集映射。
//
// ⭐ 八种资源在下游有【四种不同形状】(EpisodeView / Episode / 单个 url / Track),
// 全部收敛成契约里的一个 Episode 列表 —— 客户端因此永远只处理"一个列表",
// ⛔ 不判断单集还是多集 (设计原则 #11: 单/多集自适应在后端兜)。
//
// ⚠️ url 一律【原样取下游拼好的完整地址】。⛔ 网关不拼、不补后缀、不改 CDN 域名 ——
// 拼 URL 是业务规则, 单一来源在 media 的 URLBuilder。前端曾自己拼过第二套,
// 结果是 CF Pages 上解析到站点自身而不是 CDN。
//
// ⚠️ url 为空的条目【跳过】: 一个空 url 会让播放器静默失败,
// 而少一条分集至少是看得见的。

func episodesFromViews(views []*animev1.EpisodeView) []api.Episode {
	out := make([]api.Episode, 0, len(views))
	for _, v := range views {
		if v == nil || v.GetUrl() == "" {
			continue
		}
		e := api.Episode{Num: int(v.GetEpisode().GetEpisodeNum()), Url: v.GetUrl()}
		if t := v.GetEpisode().GetTitle(); t != "" {
			e.Title = &t
		}
		out = append(out, e)
	}
	return out
}

// ⚠️ drama 的 EpisodeView 是【扁的】(episode_num / url / title 直接在顶层),
// 而 anime 的 EpisodeView 里嵌了一个 Episode。⛔ 两者不能复用同一个函数。
func episodesFromDramaViews(views []*dramav1.EpisodeView) []api.Episode {
	out := make([]api.Episode, 0, len(views))
	for _, v := range views {
		if v == nil || v.GetUrl() == "" {
			continue
		}
		e := api.Episode{Num: int(v.GetEpisodeNum()), Url: v.GetUrl()}
		if t := v.GetTitle(); t != "" {
			e.Title = &t
		}
		out = append(out, e)
	}
	return out
}

func episodesFromMovie(eps []*moviev1.Episode) []api.Episode {
	out := make([]api.Episode, 0, len(eps))
	for _, e := range eps {
		if e == nil || e.GetUrl() == "" {
			continue
		}
		out = append(out, api.Episode{Num: int(e.GetNum()), Url: e.GetUrl()})
	}
	return out
}

func episodesFromThreed(eps []*threedv1.Episode) []api.Episode {
	out := make([]api.Episode, 0, len(eps))
	for _, e := range eps {
		if e == nil || e.GetUrl() == "" {
			continue
		}
		out = append(out, api.Episode{Num: int(e.GetNum()), Url: e.GetUrl()})
	}
	return out
}

func episodesFromClip(eps []*clipv1.Episode) []api.Episode {
	out := make([]api.Episode, 0, len(eps))
	for _, e := range eps {
		if e == nil || e.GetUrl() == "" {
			continue
		}
		out = append(out, api.Episode{Num: int(e.GetNum()), Url: e.GetUrl()})
	}
	return out
}

// singleEpisode 把"一个 url"的资源 (av / uraanime) 包成一条 num=1 的分集。
func singleEpisode(url string) []api.Episode {
	if url == "" {
		return []api.Episode{}
	}
	return []api.Episode{{Num: 1, Url: url}}
}

// episodesFromTracks 专辑的曲目 —— 同一个 Episode 形状, 多带时长与歌词。
//
// ⚠️ num 用 track_num 而不是数组下标: 曲目可能缺号 (漏转码), 用下标会让
// 第 5 首显示成第 4 首, 而那种错没有任何报错。
func episodesFromTracks(tracks []*albumv1.Track) []api.Episode {
	out := make([]api.Episode, 0, len(tracks))
	for _, t := range tracks {
		if t == nil || t.GetUrl() == "" {
			continue
		}
		e := api.Episode{Num: int(t.GetTrackNum()), Url: t.GetUrl()}
		if e.Num < 1 {
			e.Num = 1
		}
		if title := t.GetTitle(); title != "" {
			e.Title = &title
		}
		if d := t.GetDuration(); d > 0 {
			v := int(d)
			e.DurationSeconds = &v
		}
		if l := t.GetLyrics(); l != "" {
			e.Lyrics = &l
		}
		out = append(out, e)
	}
	return out
}
