package admin

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 两个人不停地改同几部: 各改各的都成功; 改同一项时后来的那个被拒绝, 不会悄悄盖掉。
// 操作记录按时间排, 每部每一项的后一条改前 = 前一条改后, 最后一条改后 = 库里现在的样子。
func TestDB_改资料_两个人同时改(t *testing.T) {
	db, svc, _ := openEditDB(t)
	mustExec(t, db, "INSERT INTO tags (id, name, tag_type) VALUES (1,'甲','av'),(2,'乙','av'),(3,'丙','av')")
	var ids []int64
	for id := range int64(6) {
		insertSample(t, db, sampleWork{mediaType: "av", id: id + 1, addedAt: reportNow})
		ids = append(ids, id+1)
	}
	type person struct {
		svc   *WorkEditService
		actor binuuid.ID
	}
	people := []person{{editServiceOn(openSameDB(t, db, "", "")), markActor}, {editServiceOn(openSameDB(t, db, "", "")), otherActor}}
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		saved  int
		denied int
		// 第一轮两个人改同一项, 都读完了才开始存: 必有一个被拒绝, 不靠运气撞上
		bothRead sync.WaitGroup
	)
	bothRead.Add(len(people))
	for i, p := range people {
		wg.Go(func() {
			random := rand.New(rand.NewPCG(uint64(i), 11))
			for n := range 25 {
				value, id, key := fmt.Sprintf("%d-%d", i, n), ids[random.IntN(3)], []string{"maker", "label"}[random.IntN(2)]
				if n == 0 {
					id, key = ids[0], "maker"
				}
				form, err := p.svc.Form(context.Background(), workRef{"av", id})
				if n == 0 {
					bothRead.Done()
					bothRead.Wait()
				}
				if err != nil {
					t.Error(err)
					return
				}
				from := form.Fields[slices.IndexFunc(form.Fields, func(f FormField) bool { return f.Key == key })].Value
				_, err = p.svc.Save(context.Background(), p.actor, workRef{"av", id}, WorkEdit{Changes: []FieldChange{{key, from, value}}, AddTags: []int64{int64(random.IntN(3) + 1)}})
				var conflict editConflictError
				mu.Lock()
				switch {
				case err == nil:
					saved++
				case errors.As(err, &conflict):
					denied++
				default:
					t.Errorf("第 %d 个人: %v", i+1, err)
				}
				mu.Unlock()
				batch := []int64{ids[random.IntN(6)], ids[random.IntN(6)], ids[random.IntN(6)]}
				tag := int64(random.IntN(3) + 1)
				if _, err := p.svc.SaveAll(context.Background(), p.actor, "av", batch, BulkEdit{RemoveTags: []int64{tag}, Fill: &FieldFill{Key: "series", Value: value}}); err != nil {
					t.Errorf("第 %d 个人批量: %v", i+1, err)
				}
			}
		})
	}
	wg.Wait()
	if saved == 0 || denied == 0 {
		t.Fatalf("对照失效: 应有存上的也有被拒绝的, 实际 %d / %d", saved, denied)
	}
	assertOperationsChain(t, db, svc, "av")
}

// assertOperationsChain 操作记录按时间排接得上, 最后与库里一致。
func assertOperationsChain(t *testing.T, db *gorm.DB, svc *WorkEditService, mediaType string) {
	t.Helper()
	var rows []struct{ Target, Field, Before, After string }
	if err := db.Raw("SELECT o.target_id AS target, k.f AS field, CAST(JSON_EXTRACT(o.before_state, CONCAT('$.', k.f)) AS CHAR) AS `before`, CAST(JSON_EXTRACT(o.after_state, CONCAT('$.', k.f)) AS CHAR) AS `after` FROM admin_operations o JOIN (SELECT 'maker' AS f UNION ALL SELECT 'label' UNION ALL SELECT 'series' UNION ALL SELECT 'tags') k ON JSON_CONTAINS_PATH(o.after_state, 'one', CONCAT('$.', k.f)) WHERE o.target_type = ? ORDER BY o.created_at, o.id", mediaType).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("对照失效: 没有操作记录")
	}
	last := map[string]string{}
	for _, r := range rows {
		key := r.Target + "." + r.Field
		if want, ok := last[key]; ok && want != r.Before {
			t.Errorf("%s: 改前是 %s, 而上一条改成了 %s", key, r.Before, want)
		}
		last[key] = r.After
	}
	for key, want := range last {
		id, field, _ := strings.Cut(key, ".")
		var n int64
		fmt.Sscan(id, &n)
		form, values := formOf(t, svc, workRef{mediaType, n})
		got := fmt.Sprintf("%q", values[field])
		if field == "tags" {
			var parts []string
			for _, tag := range form.TagIDs {
				i := slices.IndexFunc(form.Tags, func(e EditTagRow) bool { return e.ID == tag })
				parts = append(parts, fmt.Sprintf(`{"id": %d, "name": "%s"}`, tag, form.Tags[i].Name))
			}
			got = "[" + strings.Join(parts, ", ") + "]"
		}
		if got != want {
			t.Errorf("%s: 库里是 %s, 最后一条记录是 %s", key, got, want)
		}
	}
}

// 前一个还没提交: 后一个要等, 再拿到前一个改完的值 —— 看到的原值已经不对, 拒绝; 记下的时间晚于前一个。
func TestDB_改资料_后一个等前一个(t *testing.T) {
	db, _, _ := openEditDB(t)
	mustExec(t, db, filledWorks["anime"])
	ref := workRef{"anime", 1}
	first, second, third := openSameDB(t, db, "", ""), editServiceOn(openSameDB(t, db, "", "")), editServiceOn(openSameDB(t, db, "", ""))
	var clock sync.Mutex
	at := reportNow
	now := func() time.Time { clock.Lock(); defer clock.Unlock(); return at }
	second.now, third.now = now, now

	same, other := make(chan error, 1), make(chan error, 1)
	err := first.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE anime SET studio = '前一个改的' WHERE id = 1").Error; err != nil {
			return err
		}
		go func() {
			_, err := second.Save(context.Background(), otherActor, ref, WorkEdit{Changes: []FieldChange{{"studio", "社", "后一个改的"}}})
			same <- err
		}()
		go func() {
			_, err := third.Save(context.Background(), otherActor, ref, WorkEdit{Changes: []FieldChange{{"director", "导", "后一个改的"}}})
			other <- err
		}()
		select {
		case err := <-same:
			t.Errorf("前一个还没提交, 后一个就存完了 (%v)", err)
			same <- err
		case <-time.After(400 * time.Millisecond):
		}
		clock.Lock()
		at = reportNow.Add(10 * time.Second)
		clock.Unlock()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var conflict editConflictError
	if err := <-same; !errors.As(err, &conflict) || conflict.Items[0].Current != "前一个改的" {
		t.Errorf("应看到前一个改完的值并拒绝, 实际 %v", err)
	}
	if err := <-other; err != nil {
		t.Errorf("改的不是同一项, 应存上: %v", err)
	}
	if lines := editLines(t, db); len(lines) != 1 || lines[0].At != "2031-03-10 12:00:10.000000" {
		t.Errorf("时间要在等到之后再取: %+v", lines)
	}
}
