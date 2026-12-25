package library

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"
)

// 落库测试: 片单的更新时间跟着成员走 (列表按它排, 刚加过东西的排前面)。
// 时间直接读 collections 表, 不经被测的 ListCollections。
func Test落库_加入移出作品会更新片单时间(t *testing.T) {
	db := openLibraryTestDB(t)
	ctx := context.Background()
	me := newLibraryTestUser(t, db)
	svc := NewLibraryService(NewLibraryRepository(db), nil, nil, nil)
	mk := func(name string) int64 {
		t.Helper()
		v, err := svc.CreateCollection(ctx, me, name)
		if err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	older, newer := mk("先建的"), mk("后建的")
	past := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	// 每一步之前把两张都改回两天前, 看这一步动了哪一张
	rewind := func() {
		t.Helper()
		if err := db.Exec("UPDATE collections SET updated_at = ? WHERE id IN ?", past, []int64{older, newer}).Error; err != nil {
			t.Fatal(err)
		}
	}
	add := func(id int64) error { return svc.AddItem(ctx, me, id, "movie", 990301) }
	remove := func(id int64) error { return svc.RemoveItem(ctx, me, id, "movie", 990301) }

	for _, step := range []struct {
		name  string
		do    func(int64) error
		moves bool
	}{
		{"加入", add, true},
		{"已经在里面再加一次", add, false},
		{"移出", remove, true},
		{"本来就不在里面再移一次", remove, false},
	} {
		rewind()
		if err := step.do(older); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := updatedAt(t, db, older); got.After(past) != step.moves {
			t.Errorf("%s 之后这张片单的时间是 %v (原来 %v), 应变 = %v", step.name, got, past, step.moves)
		} else if step.moves && time.Since(got).Abs() > time.Minute {
			t.Errorf("%s 之后的时间不是现在: %v", step.name, got)
		}
		if got := updatedAt(t, db, newer); !got.Equal(past) {
			t.Errorf("%s 动了别的片单的时间: %v", step.name, got)
		}
	}
}

func updatedAt(t *testing.T, db *gorm.DB, id int64) time.Time {
	t.Helper()
	var at time.Time
	if err := db.Raw("SELECT updated_at FROM collections WHERE id = ?", id).Row().Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}
