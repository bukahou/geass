package library

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"gorm.io/gorm"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 落库测试: 片单归属 (ListCollections + contains_media)。
// 期望值直接查 collection_items 另算, 与返回的 containsMedia 逐个片单比对 ——
// 内存替身验不到 WHERE 少写一个条件 (如漏了 media_type, 同 id 的别的类型会被算成「收了」)。
// 每个测试用新生成的 user_id, 结束时只删这些用户的片单与成员。

func openLibraryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.Open(t)
	for _, m := range []any{&Collection{}, &CollectionItem{}} {
		if !db.Migrator().HasTable(m) {
			t.Fatalf("测试库里没有 %T 的表", m)
		}
	}
	return db
}

func newLibraryTestUser(t *testing.T, db *gorm.DB) binuuid.ID {
	t.Helper()
	id, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Where("user_id = ?", id).Delete(&Follow{}).Error; err != nil {
			t.Errorf("清理在追失败: %v", err)
		}
		var ids []int64
		if err := db.Model(&Collection{}).Where("user_id = ?", id).Pluck("id", &ids).Error; err != nil {
			t.Errorf("清理: 取片单 id 失败: %v", err)
			return
		}
		if len(ids) > 0 {
			if err := db.Where("collection_id IN ?", ids).Delete(&CollectionItem{}).Error; err != nil {
				t.Errorf("清理成员失败: %v", err)
			}
		}
		if err := db.Where("user_id = ?", id).Delete(&Collection{}).Error; err != nil {
			t.Errorf("清理片单失败: %v", err)
		}
	})
	return id
}

func Test落库_片单归属与collection_items一致(t *testing.T) {
	db := openLibraryTestDB(t)
	ctx := context.Background()
	me := newLibraryTestUser(t, db)
	other := newLibraryTestUser(t, db)
	svc := NewLibraryService(NewLibraryRepository(db), nil, nil, nil)
	const target int64 = 990201

	mk := func(u binuuid.ID, name string) int64 {
		t.Helper()
		v, err := svc.CreateCollection(ctx, u, name)
		if err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	add := func(u binuuid.ID, coll int64, mt string, id int64) {
		t.Helper()
		if err := svc.AddItem(ctx, u, coll, mt, id); err != nil {
			t.Fatal(err)
		}
	}
	hasIt := mk(me, "收了")
	sameIDOtherType := mk(me, "同 id 别的类型")
	empty := mk(me, "空的")
	add(me, hasIt, "anime", target)
	add(me, hasIt, "drama", 1)
	add(me, sameIDOtherType, "movie", target)
	add(me, sameIDOtherType, "anime", target+1)
	othersColl := mk(other, "别人的")
	add(other, othersColl, "anime", target)

	public := []string{"anime", "drama", "movie", "album"}
	got, err := collectionsIn(svc.ListCollections(ctx, me, "", public, &MediaRef{MediaType: "anime", MediaID: target}))
	if err != nil {
		t.Fatal(err)
	}

	manual := map[int64]*bool{}
	for _, v := range got {
		if v.Kind == KindAuto {
			if v.ContainsMedia != nil {
				t.Errorf("内置片单 %d 不该带 containsMedia", v.ID)
			}
			continue
		}
		if v.ID == othersColl {
			t.Fatalf("别人的片单出现在我的列表里")
		}
		manual[v.ID] = v.ContainsMedia
	}
	for _, id := range []int64{hasIt, sameIDOtherType, empty} {
		c, ok := manual[id]
		if !ok {
			t.Errorf("手建片单 %d 没出现在列表里", id)
			continue
		}
		var n int64
		if err := db.Model(&CollectionItem{}).
			Where("collection_id = ? AND media_type = ? AND media_id = ?", id, "anime", target).
			Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		if c == nil {
			t.Errorf("片单 %d 带了归属查询却没有 containsMedia", id)
		} else if *c != (n > 0) {
			t.Errorf("片单 %d 的 containsMedia=%v, collection_items 里 %d 行", id, *c, n)
		}
	}
	if c := manual[hasIt]; c == nil || !*c {
		t.Errorf("「收了」那个片单应为 true")
	}
	if c := manual[sameIDOtherType]; c == nil || *c {
		t.Errorf("只收了同 id 的电影 / 别的 anime, 应为 false")
	}

	// 不带归属查询: 一个都不带 containsMedia
	plain, err := collectionsIn(svc.ListCollections(ctx, me, "", public, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range plain {
		if v.ContainsMedia != nil {
			t.Errorf("没问归属时片单 %d 不该带 containsMedia", v.ID)
		}
	}
}

// 类型集合外的作品 (网关传公开类型时的私密作品): 明确拒绝, ⛔ 不静默回 false; 接口层映射成 invalid_argument。
func Test落库_类型集合外的作品不查归属(t *testing.T) {
	db := openLibraryTestDB(t)
	ctx := context.Background()
	me := newLibraryTestUser(t, db)
	svc := NewLibraryService(NewLibraryRepository(db), nil, nil, nil)
	coll, err := svc.CreateCollection(ctx, me, "里面有私密作品")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.AddItem(ctx, me, coll.ID, "av", 990301); err != nil {
		t.Fatal(err)
	}

	public := []string{"anime", "drama", "movie", "album"}
	if _, err := svc.ListCollections(ctx, me, "", public, &MediaRef{MediaType: "av", MediaID: 990301}); !errors.Is(err, ErrMediaOutOfTypes) {
		t.Fatalf("私密类型查归属应报 ErrMediaOutOfTypes, 实际 %v", err)
	}

	api := NewLibraryAPI(svc, nil)
	req := connect.NewRequest(&libraryv1.ListCollectionsRequest{
		MediaTypes: public, ContainsMedia: &libraryv1.MediaRef{MediaType: "av", MediaId: 990301},
	})
	req.Header().Set(MetadataKeyUserID, me.String())
	if _, err := api.ListCollections(ctx, req); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("接口层应为 invalid_argument, 实际 %v", err)
	}
	// 阳性对照: 同一个请求换成公开类型就成功
	req.Msg.ContainsMedia = &libraryv1.MediaRef{MediaType: "anime", MediaId: 990301}
	if _, err := api.ListCollections(ctx, req); err != nil {
		t.Fatalf("公开类型应成功: %v", err)
	}
}
