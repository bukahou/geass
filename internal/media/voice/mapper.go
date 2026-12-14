package voice

import (
	"sort"

	"google.golang.org/protobuf/types/known/timestamppb"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/pkg/gormdb"
)

// mapper.go: GORM model → proto message。

func voiceToProto(v *Voice) *voicev1.Voice {
	if v == nil {
		return nil
	}
	out := &voicev1.Voice{
		Id:          v.ID,
		Title:       v.Title,
		Studio:      v.Studio,
		Season:      v.Season,
		Series:      v.Series,
		EpisodeNo:   v.EpisodeNo,
		Author:      v.Author,
		Description: v.Description,
		DurationSec: v.DurationSec,
		VoiceType:   v.VoiceType,
	}
	// created_at 是 datetime, 存的是 UTC 墙上时间 (与视频各表同一约定, 见 gormdb.DatetimeUTC); 按 JST 直接转会早 9 小时。
	if !v.CreatedAt.IsZero() {
		out.CreatedAt = timestamppb.New(gormdb.DatetimeUTC(v.CreatedAt))
	}
	return out
}

func voicesToProto(items []*Voice) []*voicev1.Voice {
	out := make([]*voicev1.Voice, len(items))
	for i, v := range items {
		out[i] = voiceToProto(v)
	}
	return out
}

func voiceDetailToProto(d *VoiceDetail) *voicev1.VoiceDetail {
	if d == nil {
		return nil
	}
	return &voicev1.VoiceDetail{
		Voice:  voiceToProto(d.Voice),
		Url:    d.URL,
		TagIds: d.TagIDs,
	}
}

func pageToProto(p *Page) *voicev1.Page {
	if p == nil {
		return nil
	}
	return &voicev1.Page{
		Items:    voicesToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

func seriesToProto(items []SeriesSummary) []*voicev1.SeriesSummary {
	out := make([]*voicev1.SeriesSummary, 0, len(items))
	for _, x := range items {
		out = append(out, &voicev1.SeriesSummary{
			Series: x.Series, Studio: x.Studio, Season: x.Season, Author: x.Author, VoiceType: x.VoiceType, EpisodeCount: int32(x.EpisodeCount),
			TotalDurationSec: int32(x.TotalDurationSec), FirstEpisodeId: x.FirstEpisodeID,
		})
	}
	return out
}

func studioListToProto(l StudioList) *voicev1.ListStudiosResponse {
	items := make([]*voicev1.StudioStat, 0, len(l.Items))
	for _, st := range l.Items {
		seasons := make([]*voicev1.SeasonStat, 0, len(st.Seasons))
		for _, se := range st.Seasons {
			seasons = append(seasons, &voicev1.SeasonStat{Season: se.Season, WorkCount: int32(se.WorkCount), SeriesCount: int32(se.SeriesCount),
				WorkCounts: typeCountsToProto(se.WorkCounts)})
		}
		items = append(items, &voicev1.StudioStat{Studio: st.Studio, WorkCount: int32(st.WorkCount), SeriesCount: int32(st.SeriesCount), Seasons: seasons,
			WorkCounts: typeCountsToProto(st.WorkCounts)})
	}
	return &voicev1.ListStudiosResponse{Items: items, NoStudioWorkCount: int32(l.NoStudioWorks), NoStudioSeriesCount: int32(l.NoStudioSeries),
		NoStudioWorkCounts: typeCountsToProto(l.NoStudioWorkCounts)}
}

// typeCountsToProto 按类型名升序 (顺序固定; 给人看的先后由网关定)。
func typeCountsToProto(c TypeCounts) []*voicev1.VoiceTypeCount {
	types := make([]string, 0, len(c))
	for vt := range c {
		types = append(types, vt)
	}
	sort.Strings(types)
	out := make([]*voicev1.VoiceTypeCount, 0, len(types))
	for _, vt := range types {
		out = append(out, &voicev1.VoiceTypeCount{VoiceType: vt, Count: int32(c[vt])})
	}
	return out
}

// orderFieldFromProto 目前只有一种排序; 未指定也按最新入库。
func orderFieldFromProto(voicev1.OrderField) OrderField {
	return OrderByCreatedAt
}
