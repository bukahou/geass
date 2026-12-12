package detail

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// fakeHistoryErr 的 GetProgress 固定返回给定错误。
type fakeHistoryErr struct {
	historyv1connect.HistoryServiceClient
	err error
}

func (f fakeHistoryErr) GetProgress(context.Context, *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	return nil, f.err
}

// recordingHandler 记下 WARN 及以上的日志。
type recordingHandler struct {
	mu   sync.Mutex
	msgs []string
}

func (r *recordingHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }
func (r *recordingHandler) Handle(_ context.Context, rec slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var b strings.Builder
	b.WriteString(rec.Message)
	rec.Attrs(func(a slog.Attr) bool { b.WriteString(" " + a.Key + "=" + a.Value.String()); return true })
	r.msgs = append(r.msgs, b.String())
	return nil
}
func (r *recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *recordingHandler) WithGroup(string) slog.Handler      { return r }

func captureWarnings(t *testing.T) *recordingHandler {
	t.Helper()
	rec := &recordingHandler{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return rec
}

// 作品页的个人状态: history 故障时进度省略 (失败不阻塞), 但必须留下 WARN ——
// 否则「查不到」与「没看过」在日志里也分不出来。
// 阳性对照: NotFound 是「没看过」的正常结果, 不记 WARN。
func Test个人状态_进度取不到要留痕(t *testing.T) {
	rec := captureWarnings(t)
	h := &Handler{history: fakeHistoryErr{err: connect.NewError(connect.CodeUnavailable, errors.New("history 挂了"))}}
	if s, _ := h.myState(loggedIn(), api.MediaTypeAnime, 7); s != nil && s.WatchedSeconds != nil {
		t.Fatalf("取不到进度时不该编一个续播位置, 实际 %+v", s)
	}
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "where=detail.myState.progress") || !strings.Contains(rec.msgs[0], "unavailable") {
		t.Fatalf("history 故障应记一条 progress 的 WARN, 实际 %v", rec.msgs)
	}

	rec.msgs = nil
	h = &Handler{history: fakeHistoryErr{err: connect.NewError(connect.CodeNotFound, errors.New("没有该作品的观看记录"))}}
	h.myState(loggedIn(), api.MediaTypeAnime, 7)
	if len(rec.msgs) != 0 {
		t.Fatalf("没看过 (NotFound) 是正常结果, 不该记 WARN, 实际 %v", rec.msgs)
	}
}

// 进度取不到 (非 NotFound) 时要明说 progressUnavailable, 即使收藏 / 在追两块也都没拿到 ——
// 客户端靠它暂停上报, 否则从头播放的位置会覆盖库里的真实进度。
// 阳性对照: 没看过 (NotFound) 不带这个字段。
func Test个人状态_进度取不到时明说(t *testing.T) {
	captureWarnings(t)
	h := &Handler{history: fakeHistoryErr{err: connect.NewError(connect.CodeUnavailable, errors.New("history 挂了"))}}
	s, _ := h.myState(loggedIn(), api.MediaTypeAnime, 7)
	if s == nil || s.ProgressUnavailable == nil || !*s.ProgressUnavailable {
		t.Fatalf("history 故障时应带 progressUnavailable=true, 实际 %+v", s)
	}
	if s.WatchedSeconds != nil || s.ProgressPercent != nil {
		t.Fatalf("取不到进度时不该带任何进度值, 实际 %+v", s)
	}

	h = &Handler{history: fakeHistoryErr{err: connect.NewError(connect.CodeNotFound, errors.New("没有该作品的观看记录"))}}
	if s, _ := h.myState(loggedIn(), api.MediaTypeAnime, 7); s != nil && s.ProgressUnavailable != nil {
		t.Fatalf("没看过不是故障, 不该带 progressUnavailable, 实际 %+v", s)
	}
}

// fakeHistoryResp 的 GetProgress 固定返回给定的成功响应。
type fakeHistoryResp struct {
	historyv1connect.HistoryServiceClient
	resp *historyv1.GetProgressResponse
}

func (f fakeHistoryResp) GetProgress(context.Context, *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	return connect.NewResponse(f.resp), nil
}

// ⭐ 没有进度的类型 (专辑 / 单曲): history 照实回答 trackable=false ——
// 那不是故障, ⛔ 不带 progressUnavailable (否则客户端会以为进度服务挂了), ⛔ 不记 WARN。
// 阳性对照: 同一个 handler 遇到真故障仍带 progressUnavailable (见上一个测试)。
func Test个人状态_没有进度的类型不是故障(t *testing.T) {
	rec := captureWarnings(t)
	h := &Handler{history: fakeHistoryResp{resp: &historyv1.GetProgressResponse{Trackable: false}}}
	s, _ := h.myState(loggedIn(), api.MediaTypeSong, 7)
	if s != nil && (s.ProgressUnavailable != nil || s.ProgressPercent != nil || s.WatchedSeconds != nil) {
		t.Fatalf("没有进度的类型不该带进度或 progressUnavailable, 实际 %+v", s)
	}
	if len(rec.msgs) != 0 {
		t.Fatalf("没有进度的类型不是降级, 不该记 WARN, 实际 %v", rec.msgs)
	}
}

// 没看过: history 成功返回、item 缺失 —— 不带进度、不带 progressUnavailable、不记 WARN。
// 阳性对照: 有记录时带上进度。
func Test个人状态_没看过不带进度(t *testing.T) {
	rec := captureWarnings(t)
	h := &Handler{history: fakeHistoryResp{resp: &historyv1.GetProgressResponse{Trackable: true}}}
	if s, _ := h.myState(loggedIn(), api.MediaTypeMovie, 7); s != nil {
		t.Fatalf("没看过且其余两块也没接 ⇒ 整个省略, 实际 %+v", s)
	}
	if len(rec.msgs) != 0 {
		t.Fatalf("没看过不是降级, 不该记 WARN, 实际 %v", rec.msgs)
	}

	h = &Handler{history: fakeHistoryResp{resp: &historyv1.GetProgressResponse{Trackable: true,
		Item: &historyv1.HistoryItem{ProgressPercent: 40, WatchDuration: 600}}}}
	s, _ := h.myState(loggedIn(), api.MediaTypeMovie, 7)
	if s == nil || s.ProgressPercent == nil || *s.ProgressPercent != 40 || s.WatchedSeconds == nil || *s.WatchedSeconds != 600 {
		t.Fatalf("有记录时应带进度, 实际 %+v", s)
	}
}
