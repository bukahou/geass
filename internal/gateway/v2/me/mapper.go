package me

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// badRequest 统一 400。
func badRequest(msg string) error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(msg))
}

// downstreamType 把契约枚举翻成下游写法, 翻不出来就 400。
//
// ⛔ 翻不出来时不能传空串: 空串在 history/favorite 的 List 里语义是"全部类型",
// 于是一个非法的 mediaType 会静默变成"不过滤" —— 那是最难查的一类 bug。
func downstreamType(mt api.MediaType) (string, error) {
	d := shared.DownstreamMediaType(mt)
	if d == "" {
		return "", badRequest(fmt.Sprintf("不支持的 mediaType: %s", mt))
	}
	return d, nil
}

// optDownstreamType 用于可选的类型过滤器: 不传 = 全部类型 (空串); 传了就必须合法。
func optDownstreamType(mt *api.MediaType) (string, error) {
	if mt == nil {
		return "", nil
	}
	return downstreamType(*mt)
}

// episodeOf 集号缺省为 1 —— 与 history 表的约定一致 (非多集资源恒为 1)。
func episodeOf(ep *int) int32 {
	if ep == nil || *ep < 1 {
		return 1
	}
	return int32(*ep)
}

// playStateOf 把下游的 HistoryItem 映射成契约的 PlayState。
//
// ⚠️ 返回 ok=false 表示【该条应当跳过】: mediaType 是下游存量里认不出的写法。
// ⛔ 不要把它渲染成一张类型为空的卡 —— 客户端点进去会拿到 404。
func playStateOf(it *historyv1.HistoryItem) (api.PlayState, bool) {
	if it == nil {
		return api.PlayState{}, false
	}
	mt := shared.ContractMediaType(it.GetMediaType())
	if mt == "" {
		return api.PlayState{}, false
	}
	s := api.PlayState{
		MediaType:       mt,
		MediaId:         it.GetMediaId(),
		ProgressPercent: it.GetProgressPercent(),
		IsCompleted:     it.GetIsCompleted(),
	}
	if ep := it.GetEpisode(); ep > 0 {
		v := int(ep)
		s.Episode = &v
	}
	if d := it.GetWatchDuration(); d > 0 {
		v := int(d)
		s.WatchedSeconds = &v
	}
	if d := it.GetTotalDuration(); d > 0 {
		v := int(d)
		s.TotalSeconds = &v
	}
	if ts := it.GetPlayedAt(); ts != nil {
		t := ts.AsTime()
		s.PlayedAt = &t
	}
	// ⚠️ card 可能缺失: 下游 enrich 调 media 失败时 media_info 为 null (刻意降级)。
	// ⛔ 此时不要伪造一张标题为空的卡 —— 契约里 card 是可选的, 客户端跳过该条。
	if info := it.GetMediaInfo(); info != nil {
		c := cardFromInfo(mt, info.GetId(), info.GetTitle(), info.GetCoverUrl())
		s.Card = &c
	}
	return s, true
}

// cardFromFavorite 把下游的 FavoriteItem 映射成一张卡。ok=false 表示应跳过该条。
//
// ⚠️ 收藏列表里【只有】轻量 MediaInfo (id/标题/封面) —— 下游的 enrich 就只带这些。
// ⛔ 不要为了补齐 rating / year 在网关里对每条再打一次 media ——
// 一页 20 条就是 20 次往返, 而收藏列表并不需要那些字段。
// 真需要时正确做法是给 favorite.List 的 enrich 加字段, 那是下游改动。
func cardFromFavorite(it *favoritev1.FavoriteItem) (api.MediaCard, bool) {
	if it == nil {
		return api.MediaCard{}, false
	}
	mt := shared.ContractMediaType(it.GetMediaType())
	if mt == "" {
		return api.MediaCard{}, false
	}
	info := it.GetMediaInfo()
	if info == nil {
		// 降级: 至少把类型与 id 给出去, 客户端仍能跳详情。
		return api.MediaCard{MediaType: mt, MediaId: it.GetMediaId()}, true
	}
	return cardFromInfo(mt, it.GetMediaId(), info.GetTitle(), info.GetCoverUrl()), true
}

// cardFromInfo 是 MediaInfo → MediaCard 的唯一入口。
//
// ⚠️ mediaId 取【关系表里的 media_id】而不是 MediaInfo.id: enrich 失败或
// 下游换实现时前者一定是对的, 后者可能是零值。
func cardFromInfo(mt api.MediaType, mediaID int64, title, cover string) api.MediaCard {
	return api.MediaCard{
		MediaType: mt,
		MediaId:   mediaID,
		Title:     title,
		CoverUrl:  cover,
	}
}
