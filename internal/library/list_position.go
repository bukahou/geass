package library

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/pkg/listposition"
)

// ===== 在追与手建片单按「上一页最后一部」翻页 =====
//
// 翻页途中列表会变 (在这一页移出、在别处加入), 按「跳过前 N 部」取下一页就会漏掉或重复同样多的几部;
// 按上一页最后一部的位置取, 前面怎么变都不影响后面。那一部自己被移出了也照样接得上: 比的是排序键, 不去找那一行。
//
// 两张表的排序是同一种: 时间倒序 (在追是追的时间, 片单是加入时间)、类型、作品 id。

// ListPosition 一部作品在列表里的位置: 列表的排序键在它身上的值。
type ListPosition struct {
	SortedAt time.Time
	MediaRef
}

// ListPage 取哪一页。After 给了就从它的下一部起取 Size 部, 不看 Page; 内置片单没有位置, 只看 Page。
type ListPage struct {
	Page, Size int
	After      *ListPosition
}

// FollowList 在追列表的一页。
type FollowList struct {
	Items []*Follow
	// Total 一共在追几部 (按同一组类型过滤)
	Total int64
	// Last 这一页最后一部的位置; 空页为 nil
	Last *ListPosition
}

// CollectionDetail 一张片单与它的一页成员。
type CollectionDetail struct {
	View  *CollectionView
	Items []MediaRef
	// Total 片单里一共几部 (按同一组类型过滤)
	Total int64
	// Last 这一页最后一部的位置; 空页与内置片单为 nil
	Last *ListPosition
}

// valid 是不是一个可能由列表给出来的位置。位置经客户端手里的游标转回来, 可以被改成任何值。
func (p *ListPosition) valid() bool {
	return listposition.TimeInRange(p.SortedAt) && IsValidMediaType(p.MediaType) && p.MediaID > 0
}

// rowsAfter 只留排在这个位置之后的行; p 为 nil 时原样返回。
// ⚠️ 与 newestFirst 是同一个排序键, 改一处必须两处一起改 (两个落库的翻页测试会抓到)。
func (p *ListPosition) rowsAfter(q *gorm.DB, timeColumn string) *gorm.DB {
	if p == nil {
		return q
	}
	return q.Where(timeColumn+" <= ? AND ("+timeColumn+" < ? OR media_type > ? OR (media_type = ? AND media_id > ?))",
		p.SortedAt, p.SortedAt, p.MediaType, p.MediaType, p.MediaID)
}

// newestFirst 两张表共用的排序。二级排序用 (media_type, media_id): 时间可能同秒, 只按它排会让翻页跳行。
func newestFirst(timeColumn string) string { return timeColumn + " DESC, media_type, media_id" }

// lastItem 这一页最后一部的位置; 空页没有。
func lastItem(items []*CollectionItem) *ListPosition {
	if len(items) == 0 {
		return nil
	}
	it := items[len(items)-1]
	return &ListPosition{SortedAt: it.AddedAt, MediaRef: MediaRef{MediaType: it.MediaType, MediaID: it.MediaID}}
}

// lastFollow 同 lastItem, 在追列表用。
func lastFollow(rows []*Follow) *ListPosition {
	if len(rows) == 0 {
		return nil
	}
	f := rows[len(rows)-1]
	return &ListPosition{SortedAt: f.Since, MediaRef: MediaRef{MediaType: f.MediaType, MediaID: f.MediaID}}
}

// itemPositionFromProto 没给为 nil。
func itemPositionFromProto(p *libraryv1.CollectionItemPosition) *ListPosition {
	if p == nil {
		return nil
	}
	return positionOf(p.GetAddedAt(), p.GetMedia())
}

// followPositionFromProto 没给为 nil。
func followPositionFromProto(p *libraryv1.FollowPosition) *ListPosition {
	if p == nil {
		return nil
	}
	return positionOf(p.GetSince(), p.GetMedia())
}

// positionOf 给了位置但缺时间的留成零值时间, 由 valid 挡下 (⛔ 不当成没给)。
func positionOf(at *timestamppb.Timestamp, media *libraryv1.MediaRef) *ListPosition {
	out := &ListPosition{MediaRef: MediaRef{MediaType: media.GetMediaType(), MediaID: media.GetMediaId()}}
	if at != nil {
		out.SortedAt = at.AsTime()
	}
	return out
}

func itemPositionToProto(p *ListPosition) *libraryv1.CollectionItemPosition {
	if p == nil {
		return nil
	}
	return &libraryv1.CollectionItemPosition{AddedAt: timestamppb.New(p.SortedAt), Media: &libraryv1.MediaRef{MediaType: p.MediaType, MediaId: p.MediaID}}
}

func followPositionToProto(p *ListPosition) *libraryv1.FollowPosition {
	if p == nil {
		return nil
	}
	return &libraryv1.FollowPosition{Since: timestamppb.New(p.SortedAt), Media: &libraryv1.MediaRef{MediaType: p.MediaType, MediaId: p.MediaID}}
}
