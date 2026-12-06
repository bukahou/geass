package client

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
)

// ProgressItemOrError 把 history 查进度的两种正常结果翻回对外进度端点的既有约定:
//
//   - 有记录 → 原样返回
//   - 此类型没有进度 (trackable=false 且 item 缺失) → InvalidArgument (HTTP 400)
//   - 没有记录 (item 缺失) → NotFound (HTTP 404): 「从没看过」⛔ 不是一个进度为 0 的对象
//
// history 把后两者当成功返回 (作品页的个人状态靠它区分「没看过」与「查失败」);
// 对外的 v1 /api/history/get-progress 与 v2 /api/v2/me/playback/progress 仍按上面的状态码与文案回答。
//
// ⚠️ 先看 item 再看 trackable: 旧版 history 不带 trackable (恒为 false), 但它对没有记录 / 没有进度的类型直接回错误,
// 成功响应里一定带着 item —— 这样滚动发布期间新网关遇到旧 history 也不会把有记录的作品判成 400。
func ProgressItemOrError(mediaType string, resp *historyv1.GetProgressResponse) (*historyv1.HistoryItem, error) {
	if item := resp.GetItem(); item != nil {
		return item, nil
	}
	if !resp.GetTrackable() {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}
	return nil, errHistoryNotFound()
}

// EpisodeProgressItemOrError 按集查进度的同一约定: 没有记录 → NotFound。
func EpisodeProgressItemOrError(resp *historyv1.GetAnimeEpisodeProgressResponse) (*historyv1.HistoryItem, error) {
	if item := resp.GetItem(); item != nil {
		return item, nil
	}
	return nil, errHistoryNotFound()
}

// errHistoryNotFound 与 history 以前直接回 NotFound 时的对外文案一致。
func errHistoryNotFound() error {
	return connect.NewError(connect.CodeNotFound, errors.New("history 未找到"))
}
