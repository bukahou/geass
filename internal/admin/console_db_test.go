package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/operationlog"
)

// 用户、运维两页的落库测试。

var (
	idOne = mustID("00000000-0000-0000-0000-000000000001")
	idTwo = mustID("00000000-0000-0000-0000-000000000002")
)

func mustID(s string) binuuid.ID {
	id, err := binuuid.Parse(s)
	if err != nil {
		panic(err)
	}
	return id
}

func twoUsers(t *testing.T, db *gorm.DB) {
	t.Helper()
	mustExec(t, db, "INSERT INTO users (id, username, display_name, avatar_url, status, password_hash, created_at, updated_at) VALUES ("+
		userOne+", 'one', '甲', 'https://a.example/1.png', 1, 'secret-hash', NOW(), NOW()), ("+userTwo+", 'two', '', NULL, 1, NULL, NOW(), NOW())")
}

// 视图给得出名字, 给不出口令哈希。
func TestAdminAccounts_视图只有几列(t *testing.T) {
	db, _ := openReportDB(t)
	twoUsers(t, db)
	names, err := NewRepository(db).listAccountNames(context.Background(), []binuuid.ID{idOne, idTwo, mustID("00000000-0000-0000-0000-000000000009")})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[idOne] != (AccountName{idOne, "甲", "https://a.example/1.png"}) || names[idTwo].Name != "two" {
		t.Fatalf("名字不对: %+v", names)
	}
	var columns []string
	if err := db.Raw("SELECT column_name FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'admin_accounts' ORDER BY ordinal_position").Scan(&columns).Error; err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(columns, ","); got != "id,username,display_name,avatar_url,status,last_login_at" {
		t.Fatalf("视图多了或少了列: %s", got)
	}
}

func TestAccountsWatching(t *testing.T) {
	db, svc := openReportDB(t)
	ctx := context.Background()
	twoUsers(t, db)
	ghost := "0x00000000000000000000000000000009" // 账号已经不在了
	mustExec(t, db,
		animeRow(1, "甲作", "2020-01-01"),
		watchRow(userOne, "anime", 1, 1, "2031-03-10 08:00:00", 600), watchRow(userOne, "anime", 1, 2, "2031-03-10 09:00:00", 60),
		watchRow(userOne, "anime", 2, 1, "2030-01-01 09:00:00", 5000), // 很早以前也算进总时长
		watchRow(userTwo, "anime", 1, 1, "2031-02-08 23:59:59", 30),   // 差一秒不在近 30 天
		watchRow(ghost, "anime", 1, 1, "2031-03-10 10:00:00", 30),
		"INSERT INTO history (user_id, media_type, media_id, episode, played_at) VALUES ("+userOne+",'anime',1,1,NOW()),("+userOne+",'anime',1,2,NOW()),("+userOne+",'drama',1,1,NOW())",
		"INSERT INTO favorites (user_id, media_type, media_id) VALUES ("+userOne+",'anime',1)",
	)
	got, err := svc.AccountsWatching(ctx, []binuuid.ID{idOne, idTwo})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[binuuid.ID]AccountWatching{}
	for _, a := range got.Accounts {
		byID[a.UserID] = a
	}
	if len(byID) != 2 || byID[idOne].Seconds != 5660 || !byID[idOne].LastWatchedAt.Equal(time.Date(2031, 3, 10, 9, 0, 0, 0, siteZone)) || byID[idTwo].Seconds != 30 {
		t.Errorf("观看合计不对: %+v", byID)
	}
	if got.RecentViewers != 1 {
		t.Errorf("近 30 天看过东西的应是 1 个, 实际 %d", got.RecentViewers)
	}
	act, err := svc.AccountActivity(ctx, idOne)
	if err != nil {
		t.Fatal(err)
	}
	if act.Seconds != 5660 || act.WatchedWorks != 2 || act.Favorites != 1 || len(act.RecentWatches) != 1 || act.RecentWatches[0].Seconds != 660 {
		t.Errorf("侧板的数不对: %+v", act)
	}
	if none, err := svc.AccountActivity(ctx, mustID("00000000-0000-0000-0000-000000000007")); err != nil || none.LastWatchedAt != nil || none.Seconds != 0 {
		t.Errorf("没看过的应全是空, 实际 %+v %v", none, err)
	}
	if _, err := svc.AccountsWatching(ctx, make([]binuuid.ID, accountWatchingLimit+1)); err == nil {
		t.Error("一次问太多应拒绝")
	}
	// 最近观看: 带账号编号, 账号不在了的没有
	o := overview(t, svc)
	if o.RecentWatches[0].UserID != nil || o.RecentWatches[1].UserID == nil || *o.RecentWatches[1].UserID != idOne {
		t.Errorf("最近观看的账号编号不对: %+v", o.RecentWatches)
	}
}

// statsCache 有统计能力的缓存替身。
type statsCache struct {
	prefixCache
	stats cache.CacheStats
	err   error
}

func (c *statsCache) Stats(context.Context, string) (cache.CacheStats, error) { return c.stats, c.err }

func TestCacheReport(t *testing.T) {
	db, _ := openReportDB(t)
	mustExec(t, db, animeRow(1, "甲作", "2031-03-10 01:00:00"))
	ctx, repo := context.Background(), NewRepository(db)
	fake := &statsCache{stats: cache.CacheStats{KeyCount: 9, ByResource: map[string]int64{"anime": 4, "uraanime": 3, "tag": 2}, Hits: 1, Misses: 5}}
	groups := func(r CacheReport) map[string]string {
		out := map[string]string{}
		for _, g := range r.Groups {
			out[g.Resource] = "?"
			if g.Keys != nil {
				out[g.Resource] = fmt.Sprint(*g.Keys)
			}
		}
		return out
	}

	r, err := NewService(repo, fake, true, 12*time.Hour).CacheReport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	g := groups(r)
	if r.State != cacheOK || *r.TotalKeys != 9 || *r.HitPercent != 16 || g["anime"] != "4" || g["ura_anime"] != "3" || g["tag"] != "2" || g["movie"] != "0" || len(r.Groups) != 8 {
		t.Errorf("条数不对: %+v %v", r, g)
	}
	if strings.Join(r.Uncached, ",") != "album,voice" {
		t.Errorf("没有缓存的类型不对: %v", r.Uncached)
	}
	if at := r.Groups[0].LatestAddedAt; at == nil || !at.Equal(time.Date(2031, 3, 10, 1, 0, 0, 0, time.UTC)) {
		t.Errorf("最近入库不对: %v", at)
	}

	// 连不上: 页面照样有内容, 条数是「不知道」而不是 0
	fake.err = errors.New("连不上")
	if r, err = NewService(repo, fake, true, time.Hour).CacheReport(ctx); err != nil || r.State != cacheUnreachable || r.TotalKeys != nil || r.HitPercent != nil || groups(r)["anime"] != "?" || r.Groups[0].LatestAddedAt == nil {
		t.Errorf("连不上时不对: %+v %v", r, err)
	}
	if r, err = NewService(repo, cache.NewNoopCache(), false, time.Hour).CacheReport(ctx); err != nil || r.State != cacheOff || groups(r)["anime"] != "?" {
		t.Errorf("没有缓存时不对: %+v %v", r, err)
	}
	// 从没有人读过: 命中率是「不知道」
	fake.err, fake.stats.Hits, fake.stats.Misses = nil, 0, 0
	if r, _ = NewService(repo, fake, true, time.Hour).CacheReport(ctx); r.HitPercent != nil {
		t.Errorf("没人读过时不该有命中率: %d", *r.HitPercent)
	}
}

func TestPurgeCacheAs(t *testing.T) {
	db, _ := openReportDB(t)
	twoUsers(t, db)
	ctx := context.Background()
	keys := []string{cache.OptsKey("uraanime", "a"), cache.OptsKey("tag", "b"), cache.OptsKey("anime", "c")}
	s := NewService(NewRepository(db), &prefixCache{keys: keys}, true, time.Hour)
	for _, tc := range []struct {
		resource string
		want     int64
		tail     string
		name     string
	}{{"ura_anime", 1, "缓存 (1 条)", "ura_anime"}, {"tag", 1, "缓存 (1 条)", "tag"}, {"", 3, "缓存 (3 条)", ""}} {
		n, recorded, err := s.PurgeCacheAs(ctx, idOne, tc.resource)
		if err != nil || !recorded || n != tc.want {
			t.Fatalf("清 %q: %d %v %v", tc.resource, n, recorded, err)
		}
		p, err := s.ListOperations(ctx, operationCache, 1)
		if err != nil {
			t.Fatal(err)
		}
		if op := p.Operations[0]; op.Lead != "清除了" || op.Tail != tc.tail || op.Samples[0].Kind != subjectCache || op.Samples[0].Name != tc.name || op.Actor == nil || op.Actor.Name != "甲" {
			t.Fatalf("记录不对: %+v", op)
		}
	}
	if _, _, err := s.PurgeCacheAs(ctx, idOne, "album"); !errors.Is(err, ErrNoMediaCache) {
		t.Fatalf("没有缓存的类型应拒绝, 实际 %v", err)
	}
	if p, _ := s.ListOperations(ctx, operationCache, 1); p.Total != 3 {
		t.Fatalf("被拒的不记, 实际 %d 条", p.Total)
	}
	mustExec(t, db, "DROP TABLE admin_operations")
	if n, recorded, err := s.PurgeCacheAs(ctx, idOne, "anime"); err != nil || recorded || n != 1 {
		t.Fatalf("清了但没记上时要说出来, 实际 %d %v %v", n, recorded, err)
	}
}

type rawOperation struct {
	id            string // 操作编号的最后两位
	action        string
	targetType    string
	targetID      string
	before, after any
	at            string
}

func insertOperations(t *testing.T, db *gorm.DB, actor binuuid.ID, rows ...rawOperation) {
	t.Helper()
	for _, r := range rows {
		before, _ := json.Marshal(r.before)
		after, _ := json.Marshal(r.after)
		if err := db.Exec("INSERT INTO admin_operations (operation_id, actor_id, action, target_type, target_id, before_state, after_state, created_at) VALUES (?,?,?,?,?,?,?,?)",
			mustID("00000000-0000-0000-0000-0000000000"+r.id), actor, r.action, r.targetType, r.targetID, string(before), string(after), r.at).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func TestListOperations(t *testing.T) {
	db, _ := openReportDB(t)
	twoUsers(t, db)
	ctx := context.Background()
	mustExec(t, db, animeRow(1, "甲作", "2020-01-01"), animeRow(2, "乙作", "2020-01-01"))
	type m = map[string]any
	long := strings.Repeat("长", 500)
	insertOperations(t, db, idOne,
		// 批量: 两个对象改到的项不同, 一句话里要合在一起
		rawOperation{"01", "work.bulk_edit", "anime", "1", m{"studio": ""}, m{"studio": "某社"}, "2031-03-01 10:00:00"},
		rawOperation{"01", "work.bulk_edit", "anime", "2", m{"studio": "", "tags": []m{}}, m{"studio": "某社", "tags": []m{{"id": 1, "name": "日常"}, {"id": 2, "name": "治愈"}}}, "2031-03-01 10:00:00"},
		rawOperation{"02", "work.edit", "anime", "1", m{"description": "旧", "title_cn": "旧名", "anime_type": "TV"}, m{"description": long, "title_cn": "甲作", "anime_type": "Movie"}, "2031-03-01 11:00:00"},
		rawOperation{"03", "quality.mark", "anime", "1", m{"mark": "none"}, m{"mark": "replace"}, "2031-03-01 12:00:00"},
		rawOperation{"04", "quality.mark", "anime", "99", m{"mark": "replace"}, m{"mark": "none"}, "2031-03-01 13:00:00"},
		rawOperation{"05", operationlog.ActionPermissionGrant, "user", idTwo.String(), operationlog.PermissionState{Permission: "content:adult"}, operationlog.PermissionState{Permission: "content:adult", Granted: true}, "2031-03-01 14:00:00"},
		rawOperation{"06", operationlog.ActionPermissionRevoke, "user", idTwo.String(), operationlog.PermissionState{Permission: "user:manage", Granted: true}, operationlog.PermissionState{Permission: "user:manage"}, "2031-03-01 15:00:00"},
		rawOperation{"07", operationlog.ActionStatusChange, "user", idTwo.String(), operationlog.StatusState{Status: "active"}, operationlog.StatusState{Status: "banned"}, "2031-03-01 16:00:00"},
		rawOperation{"08", operationlog.ActionStatusChange, "user", idTwo.String(), operationlog.StatusState{Status: "banned"}, operationlog.StatusState{Status: "active"}, "2031-03-01 17:00:00"},
		rawOperation{"09", operationlog.ActionDeviceRevoke, "user", idTwo.String(), operationlog.DevicesState{Name: "Chrome · macOS", Count: 1}, operationlog.DevicesState{}, "2031-03-01 18:00:00"},
		rawOperation{"10", operationlog.ActionDeviceRevokeAll, "user", "00000000-0000-0000-0000-000000000009", operationlog.DevicesState{Count: 3}, operationlog.DevicesState{}, "2031-03-01 19:00:00"},
		rawOperation{"11", operationlog.ActionLockoutRelease, "address", "203.0.113.9", operationlog.LockoutState{Locked: true, Failures: 12}, operationlog.LockoutState{}, "2031-03-01 20:00:00"},
		rawOperation{"12", "someday.new", "thing", "x", nil, nil, "2031-03-01 21:00:00"},
	)
	insertOperations(t, db, idOne,
		rawOperation{"14", operationlog.ActionAccountCreate, "user", idTwo.String(), nil, operationlog.AccountState{Username: "two"}, "2031-03-02 10:00:00"},
		rawOperation{"15", operationlog.ActionSetupCodeIssue, "user", idTwo.String(), operationlog.SetupCodeState{}, operationlog.SetupCodeState{Issued: true}, "2031-03-02 11:00:00"},
		rawOperation{"16", operationlog.ActionSetupCodeIssue, "user", idTwo.String(), operationlog.SetupCodeState{}, operationlog.SetupCodeState{Issued: true, Revoked: true}, "2031-03-02 12:00:00"},
		rawOperation{"17", operationlog.ActionSetupCodeIssue, "user", idTwo.String(), operationlog.SetupCodeState{}, operationlog.SetupCodeState{Revoked: true}, "2031-03-02 13:00:00"},
	)
	insertOperations(t, db, mustID("00000000-0000-0000-0000-000000000009"), rawOperation{"13", operationlog.ActionLockoutRelease, "user", idOne.String(), operationlog.LockoutState{Locked: true, Failures: 10}, operationlog.LockoutState{}, "2031-03-01 22:00:00"})

	s := NewService(NewRepository(db), cache.NewNoopCache(), false, time.Hour)
	p, err := s.ListOperations(ctx, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 17 || p.PageCount != 1 || len(p.Operations) != 17 {
		t.Fatalf("应有 17 次操作, 实际 %+v", p)
	}
	var got []string
	for _, op := range p.Operations {
		var names []string
		for _, o := range op.Samples {
			names = append(names, o.Name)
		}
		got = append(got, fmt.Sprintf("%s[%s]%s", op.Lead, strings.Join(names, "|"), op.Tail))
	}
	want := []string{
		"没能给[two]发出设定码 (出错了)", "重置了[two]的密码: 旧密码作废, 全部设备退出登录, 并发了设定码", "给[two]发了设定码", "新建了账号[two]",
		"解开了[甲]的登录锁定", "someday.new[thing x]", "解开了[203.0.113.9]的登录锁定",
		"让[00000000-0000-0000-0000-000000000009]的全部 3 台设备退出了登录", "让[two]的 Chrome · macOS 退出了登录", "解除了[two]的封禁", "封禁了[two]",
		"收回了[two]的「管理员」权限", "给了[two]「私密内容」权限", "撤销了[#99]的画质标记", "把[甲作]标成了「要换源」",
		"改了[甲作]的中文名、简介、形式", "改了[甲作|乙作]的制作公司、标签",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 条: 应是 %s, 实际 %s", i, want[i], got[i])
		}
	}
	if p.Operations[4].Actor != nil || p.Operations[5].Actor == nil || p.Operations[5].Actor.Name != "甲" {
		t.Error("账号不在了的操作人应为空, 其余要有名字")
	}
	if last := p.Operations[16]; last.Subjects != 2 || !last.At.Equal(time.Date(2031, 3, 1, 10, 0, 0, 0, siteZone)) {
		t.Errorf("批量的条数或时间不对: %+v", last)
	}
	if o := p.Operations[13].Samples[0]; !o.Gone || o.Work != (workRef{"anime", 99}) {
		t.Errorf("作品不在了应标出来: %+v", o)
	}
	for kind, n := range map[operationKind]int64{operationQuality: 2, operationWork: 2, operationAccount: 12, operationCache: 0} {
		if p, err := s.ListOperations(ctx, kind, 1); err != nil || p.Total != n || int64(len(p.Operations)) != n {
			t.Errorf("分类 %d 应有 %d 条, 实际 %+v %v", kind, n, p.Total, err)
		}
	}
	if p, err := s.ListOperations(ctx, 0, 2); err != nil || len(p.Operations) != 0 {
		t.Errorf("超过最后一页给空, 实际 %v %v", p, err)
	}

	d, err := s.GetOperation(ctx, mustID("00000000-0000-0000-0000-000000000002"))
	if err != nil || len(d) != 1 {
		t.Fatal(d, err)
	}
	if c := d[0].Changes; len(c) != 3 || c[0] != (OperationChange{"中文名", "旧名", "甲作"}) || c[1].Label != "简介" || c[1].After != strings.Repeat("长", 120)+"…" || c[2] != (OperationChange{"形式", "TV", "剧场版"}) {
		t.Errorf("改前改后不对: %+v", c)
	}
	if d, _ = s.GetOperation(ctx, mustID("00000000-0000-0000-0000-000000000001")); len(d) != 2 || d[1].Changes[1] != (OperationChange{"标签", "", "日常、治愈"}) {
		t.Errorf("批量的详情不对: %+v", d)
	}
	for id, want := range map[string][]OperationChange{
		"14": {{"用户名", "", "two"}}, "15": {{"设定码", "", "已发出, 等本人设密码"}},
		"16": {{"设定码", "", "已发出, 等本人设密码"}, {"旧密码", "", "已作废"}}, "17": {{"设定码", "", "没有发出"}},
	} {
		if d, err := s.GetOperation(ctx, mustID("00000000-0000-0000-0000-0000000000"+id)); err != nil || len(d) != 1 || !slices.Equal(d[0].Changes, want) {
			t.Errorf("%s 的改前改后不对: %+v %v", id, d, err)
		}
	}
	if _, err := s.GetOperation(ctx, mustID("00000000-0000-0000-0000-000000000077")); !errors.Is(err, ErrOperationNotFound) {
		t.Errorf("没有这次操作, 实际 %v", err)
	}
}

// 每一种会写进记录的操作都要有写法, 否则页面上只剩一个英文名。
func TestOperationRules_都有写法(t *testing.T) {
	for _, action := range []string{
		qualityMarkAction, workEditAction, workBulkEditAction, cachePurgeAction,
		operationlog.ActionPermissionGrant, operationlog.ActionPermissionRevoke, operationlog.ActionStatusChange,
		operationlog.ActionDeviceRevoke, operationlog.ActionDeviceRevokeAll, operationlog.ActionLockoutRelease,
		operationlog.ActionAccountCreate, operationlog.ActionSetupCodeIssue,
	} {
		if _, ok := operationRules[action]; !ok {
			t.Errorf("%s 没有写法", action)
		}
	}
}
