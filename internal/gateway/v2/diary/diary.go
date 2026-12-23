// Package diary 是 API v2 日记端点的 BFF 层。
//
// ⭐ 日记是【观看记录的自动聚合】(用户 2026-09-08 裁定), 原料是 history 服务的
// watch_log 表。⛔ 不是用户手写的条目 —— 本包没有任何写操作。
//
// ⚠️ 纯转发 + DTO 映射: 按天聚合、连续天数、时区切日全在 history 服务里。
package diary

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// dateLayout 日期串格式。
const dateLayout = "2006-01-02"

// 切日的时区显式传给下游 (shared.SiteZoneName), 让「按哪个时区切日」在契约上有个来源,
// ⛔ 而不是依赖下游的默认值。

// Handler 实现 v2 StrictServerInterface 的日记子集。
type Handler struct {
	history historyv1connect.HistoryServiceClient
}

// NewHandler 构造 diary BFF handler。
func NewHandler(h historyv1connect.HistoryServiceClient) *Handler { return &Handler{history: h} }

// GetDiary GET /api/v2/me/diary?month=YYYY-MM。
// ⭐ 内容领域 (日记 A): 不传 domain = 只算公开作品, 由 history 在 SQL 里过滤。
func (h *Handler) GetDiary(ctx context.Context, req api.GetDiaryRequestObject) (api.GetDiaryResponseObject, error) {
	f, err := shared.ResolveMeDomain(ctx, req.Params.Domain, nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.history.DiaryByMonth(ctx, client.NewMediaRequest(ctx,
		&historyv1.DiaryByMonthRequest{Month: req.Params.Month, Timezone: shared.SiteZoneName, MediaTypes: f.Set}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetDays()
	days := make([]api.DiaryDay, 0, len(raw))
	for _, d := range raw {
		days = append(days, dayOf(d))
	}
	// 日记的正文 (哪天看了什么、多久) 不依赖作品信息: 全都没取到也照出, 只在 missing 里说缺几部
	var fails shared.Failures
	var entries []*historyv1.DiaryEntry
	for _, d := range raw {
		entries = append(entries, d.GetEntries()...)
	}
	shared.AddUnfetched(ctx, &fails, "me.diary", entries)
	return api.GetDiary200JSONResponse{Days: days, Missing: fails.Missing()}, nil
}

// GetDiarySummary GET /api/v2/me/diary/summary?month=YYYY-MM。
// ⭐ 小结与热力图同一口径 (只算领域内作品)。
func (h *Handler) GetDiarySummary(ctx context.Context, req api.GetDiarySummaryRequestObject) (api.GetDiarySummaryResponseObject, error) {
	f, err := shared.ResolveMeDomain(ctx, req.Params.Domain, nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.history.DiarySummary(ctx, client.NewMediaRequest(ctx,
		&historyv1.DiarySummaryRequest{Month: req.Params.Month, Timezone: shared.SiteZoneName, MediaTypes: f.Set}))
	if err != nil {
		return nil, err
	}
	m := resp.Msg
	out := api.DiarySummary{
		Month: m.GetMonth(), Titles: int(m.GetTitles()),
		Episodes: int(m.GetEpisodes()), Seconds: int(m.GetSeconds()),
		StreakDays: int(m.GetStreakDays()),
	}
	if d := m.GetBusiestDate(); d != "" {
		if t, err := time.Parse(dateLayout, d); err == nil {
			v := openapi_types.Date{Time: t}
			out.BusiestDate = &v
			n := int(m.GetBusiestEpisodes())
			out.BusiestEpisodes = &n
		}
	}
	days := make([]api.DayCount, 0, len(m.GetDays()))
	for _, d := range m.GetDays() {
		t, err := time.Parse(dateLayout, d.GetDate())
		if err != nil {
			continue // ⚠️ 解不出的日期跳过, ⛔ 不让整个小结失败
		}
		days = append(days, api.DayCount{Date: openapi_types.Date{Time: t}, Episodes: int(d.GetEpisodes())})
	}
	out.Days = days
	return api.GetDiarySummary200JSONResponse(out), nil
}

// dayOf 把下游的一天映射成契约形状。
func dayOf(d *historyv1.DiaryDay) api.DiaryDay {
	out := api.DiaryDay{Episodes: int(d.GetEpisodes()), Seconds: int(d.GetSeconds())}
	if t, err := time.Parse(dateLayout, d.GetDate()); err == nil {
		out.Date = openapi_types.Date{Time: t}
	}
	entries := make([]api.DiaryEntry, 0, len(d.GetEntries()))
	for _, e := range d.GetEntries() {
		mt := shared.ContractMediaType(e.GetMediaType())
		if mt == "" {
			// ⚠️ 存量里认不出的类型跳过这一条, ⛔ 不渲染一张点不开的卡。
			continue
		}
		en := api.DiaryEntry{
			MediaType: mt, MediaId: e.GetMediaId(),
			EpisodeFrom: int(e.GetEpisodeFrom()), EpisodeTo: int(e.GetEpisodeTo()),
			Seconds: int(e.GetSeconds()),
		}
		// ⚠️ 下游给的是不带时区的本地墙上时间 (已按用户时区换算过),
		// 这里补上 JST 偏移再交给客户端 —— ⛔ 直接当 UTC 解析会差 9 小时。
		if t, err := time.ParseInLocation("2006-01-02T15:04:05", e.GetStartedAt(), shared.SiteZone); err == nil {
			en.StartedAt = &t
		}
		// ⚠️ card 可缺失: 作品已经不在库里, 或下游这次没取到作品信息 (后一种由 missing 说明)。
		// ⛔ 此时不伪造一张空卡 —— 日记正文 (你看了什么) 仍然有意义。
		if info := e.GetMediaInfo(); info != nil {
			c := shared.CardFromHistoryInfo(mt, e.GetMediaId(), info)
			en.Card = &c
		}
		entries = append(entries, en)
	}
	out.Entries = entries
	return out
}
