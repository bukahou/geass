package voice

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
)

// mapper.go: GORM model → proto message。

func voiceToProto(v *Voice) *voicev1.Voice {
	if v == nil {
		return nil
	}
	out := &voicev1.Voice{
		Id:          v.ID,
		Title:       v.Title,
		Series:      v.Series,
		EpisodeNo:   v.EpisodeNo,
		Author:      v.Author,
		Description: v.Description,
		DurationSec: v.DurationSec,
		VoiceType:   v.VoiceType,
	}
	if !v.CreatedAt.IsZero() {
		out.CreatedAt = timestamppb.New(v.CreatedAt)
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

// orderFieldFromProto 目前只有一种排序; 未指定也按最新入库。
func orderFieldFromProto(voicev1.OrderField) OrderField {
	return OrderByCreatedAt
}
