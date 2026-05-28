package tag

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	tagv1 "github.com/bukahou/geass-go/gen/media/tag/v1"
)

// tagToProto 把 GORM model 转成 proto Tag。
func tagToProto(t *Tag) *tagv1.Tag {
	if t == nil {
		return nil
	}
	return &tagv1.Tag{
		Id:        t.ID,
		Name:      t.Name,
		TagType:   t.TagType,
		CreatedAt: timestampOrNil(t.CreatedAt),
	}
}

// tagsToProto 批量转换。
func tagsToProto(items []*Tag) []*tagv1.Tag {
	result := make([]*tagv1.Tag, len(items))
	for i, t := range items {
		result[i] = tagToProto(t)
	}
	return result
}

// timestampOrNil 零值 time.Time 转成 nil (proto 不传字段)。
func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
