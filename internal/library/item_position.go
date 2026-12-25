package library

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// ===== 手建片单按「上一页最后一部」翻页 =====
//
// 翻页途中成员会变 (在这一页移出、在别处加入), 按「跳过前 N 部」取下一页就会漏掉或重复同样多的几部;
// 按上一页最后一部的位置取, 前面怎么变都不影响后面。那一部自己被移出了也照样接得上: 比的是排序键, 不去找那一行。

// ItemPosition 一个成员在列表里的位置: 列表的排序键 (加入时间倒序、类型、作品 id) 在它身上的值。
type ItemPosition struct {
	AddedAt time.Time
	MediaRef
}

// ItemPage 取哪一页成员。After 给了就从它的下一部起取 Size 部, 不看 Page; 内置片单没有位置, 只看 Page。
type ItemPage struct {
	Page, Size int
	After      *ItemPosition
}

// CollectionDetail 一张片单与它的一页成员。
type CollectionDetail struct {
	View  *CollectionView
	Items []MediaRef
	// Total 片单里一共几部 (按同一组类型过滤)
	Total int64
	// Last 这一页最后一部的位置; 空页与内置片单为 nil
	Last *ItemPosition
}

// valid 是不是一个可能由列表给出来的位置。位置经客户端手里的游标转回来, 可以被改成任何值:
// 年份离谱的时间数据库驱动会报错, 那是请求的问题, ⛔ 不能变成内部错误。
func (p *ItemPosition) valid() bool {
	year := p.AddedAt.UTC().Year()
	return year >= 1970 && year < 9999 && IsValidMediaType(p.MediaType) && p.MediaID > 0
}

// lastPosition 这一页最后一部的位置; 空页没有。
func lastPosition(items []*CollectionItem) *ItemPosition {
	if len(items) == 0 {
		return nil
	}
	it := items[len(items)-1]
	return &ItemPosition{AddedAt: it.AddedAt, MediaRef: MediaRef{MediaType: it.MediaType, MediaID: it.MediaID}}
}

// positionFromProto 没给为 nil。给了但缺时间的留成零值时间, 由 valid 挡下 (⛔ 不当成没给)。
func positionFromProto(p *libraryv1.CollectionItemPosition) *ItemPosition {
	if p == nil {
		return nil
	}
	out := &ItemPosition{MediaRef: MediaRef{MediaType: p.GetMedia().GetMediaType(), MediaID: p.GetMedia().GetMediaId()}}
	if at := p.GetAddedAt(); at != nil {
		out.AddedAt = at.AsTime()
	}
	return out
}

func positionToProto(p *ItemPosition) *libraryv1.CollectionItemPosition {
	if p == nil {
		return nil
	}
	return &libraryv1.CollectionItemPosition{
		AddedAt: timestamppb.New(p.AddedAt), Media: &libraryv1.MediaRef{MediaType: p.MediaType, MediaId: p.MediaID},
	}
}
