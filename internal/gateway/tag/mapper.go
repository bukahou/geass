// mapper.go: proto Tag → 对外 DTO Tag (字段一一对应, DB 真实结构单一 name)。
package tag

import (
	tagv1 "github.com/bukahou/geass-go/gen/media/tag/v1"
	api "github.com/bukahou/geass-go/gen/openapi"
)

func toTagDTO(p *tagv1.Tag) api.Tag {
	if p == nil {
		return api.Tag{}
	}
	return api.Tag{Id: p.Id, Name: p.Name, TagType: p.TagType}
}

func toTagDTOs(ps []*tagv1.Tag) []api.Tag {
	out := make([]api.Tag, 0, len(ps))
	for _, p := range ps {
		out = append(out, toTagDTO(p))
	}
	return out
}
