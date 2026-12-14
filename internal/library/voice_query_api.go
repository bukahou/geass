package library

import (
	"context"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// 音声组合筛选与音声页的 handler: 只做身份要求与错误映射, 规则全在 VoiceQueryService。
// ⭐ 都要调用者: 列表与部数都带个人记录, 没有身份时 ⛔ 不给一份「没有个人记录」的结果冒充。

func (a *API) QueryVoices(ctx context.Context, req *connect.Request[libraryv1.QueryVoicesRequest]) (*connect.Response[libraryv1.QueryVoicesResponse], error) {
	if _, err := extractUserID(req); err != nil {
		return nil, err
	}
	resp, err := a.voice.QueryVoices(ctx, req.Msg)
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	return connect.NewResponse(resp), nil
}

func (a *API) GetVoiceFilterOptions(ctx context.Context, req *connect.Request[libraryv1.GetVoiceFilterOptionsRequest]) (*connect.Response[libraryv1.GetVoiceFilterOptionsResponse], error) {
	if _, err := extractUserID(req); err != nil {
		return nil, err
	}
	resp, err := a.voice.GetVoiceFilterOptions(ctx, req.Msg.GetVoiceType())
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	return connect.NewResponse(resp), nil
}

func (a *API) GetVoiceHome(ctx context.Context, req *connect.Request[libraryv1.GetVoiceHomeRequest]) (*connect.Response[libraryv1.GetVoiceHomeResponse], error) {
	uid, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	resp, err := a.voice.GetVoiceHome(ctx, uid.String(), req.Msg)
	if err != nil {
		return nil, mapErr(ctx, err)
	}
	return connect.NewResponse(resp), nil
}
