package client

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	"github.com/bukahou/geass/internal/library"
	"github.com/bukahou/geass/internal/mediatype"
	otelx "github.com/bukahou/geass/pkg/otel"
)

// 音声组合筛选的三路素材 (media 目录 / history 播放记录 / favorite 收藏与评分)。
// ⭐ 都是「一次取全」的 RPC (下游各自有上限, 超了报错而不是截断), ⛔ 不按页拉、不按 id 分批。

// VoiceCatalogClient 这一库的全部各集 (media)。目录与人无关, 不带调用者。
type VoiceCatalogClient struct {
	voice voicev1connect.VoiceServiceClient
}

// NewVoiceCatalogClient 构造 media 侧的音声目录查询。
func NewVoiceCatalogClient(baseURL string) *VoiceCatalogClient {
	return &VoiceCatalogClient{voice: voicev1connect.NewVoiceServiceClient(otelx.NewHTTPClient(10*time.Second), baseURL)}
}

var _ library.VoiceCatalogSource = (*VoiceCatalogClient)(nil)

func (c *VoiceCatalogClient) ListVoiceCatalog(ctx context.Context, voiceType string) (library.VoiceCatalog, error) {
	r, err := c.voice.ListCatalog(ctx, connect.NewRequest(&voicev1.ListCatalogRequest{VoiceType: voiceType}))
	if err != nil {
		return library.VoiceCatalog{}, err
	}
	out := make([]library.VoiceEntry, 0, len(r.Msg.GetItems()))
	for _, e := range r.Msg.GetItems() {
		ve := library.VoiceEntry{ID: e.GetId(), DurationSec: e.GetDurationSec(), Authors: e.GetAuthors(), TagIDs: e.GetTagIds(), InSeries: e.GetInSeries()}
		if e.GetCreatedAt().IsValid() {
			ve.CreatedUnix = e.GetCreatedAt().AsTime().Unix()
		}
		out = append(out, ve)
	}
	series := make([]library.VoiceSeries, 0, len(r.Msg.GetSeries()))
	for _, g := range r.Msg.GetSeries() {
		series = append(series, library.VoiceSeries{Name: g.GetName(), Studio: g.GetStudio(), Author: g.GetAuthor(), IDs: g.GetEpisodeIds()})
	}
	return library.VoiceCatalog{Entries: out, Series: series}, nil
}

// VoiceProgressClient 调用者的全部音声播放记录 (history)。
type VoiceProgressClient struct {
	history historyv1connect.HistoryServiceClient
}

// NewVoiceProgressClient 构造 history 侧的音声进度查询。
func NewVoiceProgressClient(baseURL string) *VoiceProgressClient {
	return &VoiceProgressClient{history: historyv1connect.NewHistoryServiceClient(otelx.NewHTTPClient(10*time.Second), baseURL)}
}

var _ library.VoiceProgressSource = (*VoiceProgressClient)(nil)

// errVoiceNotTrackable history 说音声不记进度 —— 那是两边对类型的认识不一致, 报错而不是当成「全都没听过」。
var errVoiceNotTrackable = errors.New("history 不记音声的播放进度, 无法按播放记录筛选")

func (c *VoiceProgressClient) ListVoiceProgress(ctx context.Context) ([]library.VoiceProgress, error) {
	r, err := c.history.ListProgressByType(ctx, withCaller(ctx, &historyv1.ListProgressByTypeRequest{MediaType: mediatype.Voice}))
	if err != nil {
		return nil, err
	}
	if !r.Msg.GetTrackable() {
		return nil, errVoiceNotTrackable
	}
	out := make([]library.VoiceProgress, 0, len(r.Msg.GetItems()))
	for _, it := range r.Msg.GetItems() {
		out = append(out, library.VoiceProgress{MediaID: it.GetMediaId(), Progress: it.GetProgress(), PlayedAt: it.GetPlayedAt().AsTime()})
	}
	return out, nil
}

// VoiceMarkClient 调用者在音声上的全部收藏与评分 (favorite)。
type VoiceMarkClient struct {
	favorite favoritev1connect.FavoriteServiceClient
}

// NewVoiceMarkClient 构造 favorite 侧的音声收藏与评分查询。
func NewVoiceMarkClient(baseURL string) *VoiceMarkClient {
	return &VoiceMarkClient{favorite: favoritev1connect.NewFavoriteServiceClient(otelx.NewHTTPClient(10*time.Second), baseURL)}
}

var _ library.VoiceMarkSource = (*VoiceMarkClient)(nil)

// errVoiceNoRatingLevels favorite 说音声能打分却没给档位 —— 报错而不是当成「哪一档都照常推荐」, 否则 1–2 星会静默回到随机里。
var errVoiceNoRatingLevels = errors.New("favorite 没给评分档位, 无法判断哪些评分不再推荐")

func (c *VoiceMarkClient) ListVoiceMarks(ctx context.Context) (library.VoiceMarks, error) {
	r, err := c.favorite.ListMarks(ctx, withCaller(ctx, &favoritev1.ListMarksRequest{MediaType: mediatype.Voice}))
	if err != nil {
		return library.VoiceMarks{}, err
	}
	m := library.VoiceMarks{Favorited: map[int64]bool{}, Stars: map[int64]int32{}, NotRecommendedStars: map[int32]bool{}}
	if r.Msg.GetRateable() && len(r.Msg.GetLevels()) == 0 {
		return library.VoiceMarks{}, errVoiceNoRatingLevels
	}
	for _, l := range r.Msg.GetLevels() {
		if l.GetNotRecommended() {
			m.NotRecommendedStars[l.GetStars()] = true
		}
	}
	for _, id := range r.Msg.GetFavoritedIds() {
		m.Favorited[id] = true
	}
	for _, rt := range r.Msg.GetRatings() {
		m.Stars[rt.GetMediaId()] = rt.GetStars()
	}
	return m, nil
}
