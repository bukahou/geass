package admin

import (
	"context"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/identity"
)

func asActor[T any](msg *T) *connect.Request[T] {
	req := withPerms(msg, "user:manage")
	req.Header().Set(identity.HeaderUserID, markActor.String())
	return req
}

// 权限与身份都在碰数据库之前判断 (service 是 nil, 碰到就崩)。
func TestEditAPI_没有权限或不知道是谁(t *testing.T) {
	ctx := context.Background()
	api := NewAPI(nil, nil, nil, nil, nil)
	for _, perms := range []string{"", "content:adult", "content:manage"} {
		calls := map[string]error{}
		_, calls["清单"] = api.ListWorkSelection(ctx, withPerms(&adminv1.ListWorkSelectionRequest{}, perms))
		_, calls["表单"] = api.GetWorkForm(ctx, withPerms(&adminv1.GetWorkFormRequest{}, perms))
		_, calls["保存"] = api.SaveWork(ctx, withPerms(&adminv1.SaveWorkRequest{}, perms))
		_, calls["批量表单"] = api.GetBulkForm(ctx, withPerms(&adminv1.GetBulkFormRequest{}, perms))
		_, calls["批量保存"] = api.SaveWorks(ctx, withPerms(&adminv1.SaveWorksRequest{}, perms))
		for name, err := range calls {
			if connect.CodeOf(err) != connect.CodePermissionDenied {
				t.Errorf("permissions=%q: %s应拒绝, 实际 %v", perms, name, err)
			}
		}
	}
	if _, err := api.SaveWork(ctx, withPerms(&adminv1.SaveWorkRequest{}, "*")); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("不知道是谁就不能保存, 实际 %v", err)
	}
	if _, err := api.SaveWorks(ctx, withPerms(&adminv1.SaveWorksRequest{}, "*")); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("不知道是谁就不能批量保存, 实际 %v", err)
	}
}

// 各种拒绝各有各的错误码; 被别人改过的带着明细。
func TestDB_EditAPI_错误码与明细(t *testing.T) {
	db, svc, _ := openEditDB(t)
	mustExec(t, db, filledWorks["movie"], "INSERT INTO movie (id, title_cn, media_folder) VALUES (2, 'Her', '/m2/')")
	ctx := context.Background()
	api := NewAPI(nil, nil, svc.works, nil, svc)
	change := func(id int64, key, from, to string) *connect.Request[adminv1.SaveWorkRequest] {
		return asActor(&adminv1.SaveWorkRequest{MediaType: "movie", MediaId: id, Changes: []*adminv1.FieldChange{{Key: key, From: from, To: to}}})
	}
	for name, tc := range map[string]struct {
		req  *connect.Request[adminv1.SaveWorkRequest]
		code connect.Code
	}{
		"写错了":   {change(1, "release_date", "2014-07-03", "明天"), connect.CodeInvalidArgument},
		"不在片库":  {change(404, "tagline", "", "x"), connect.CodeNotFound},
		"编号 0":  {change(0, "tagline", "", "x"), connect.CodeNotFound},
		"撞名":    {change(1, "title_cn", "中", "Her"), connect.CodeAlreadyExists},
		"被人改过了": {change(1, "country", "FR", "JP"), connect.CodeAborted},
	} {
		if _, err := api.SaveWork(ctx, tc.req); connect.CodeOf(err) != tc.code {
			t.Errorf("%s: 应回 %v, 实际 %v", name, tc.code, err)
		}
	}
	_, err := api.SaveWork(ctx, change(1, "country", "FR", "JP"))
	var got string
	if e, ok := err.(*connect.Error); ok {
		for _, d := range e.Details() {
			if value, err := d.Value(); err == nil {
				if conflict, ok := value.(*adminv1.EditConflict); ok {
					for _, it := range conflict.GetItems() {
						got += strings.Join([]string{it.GetKey(), it.GetLabel(), it.GetCurrent(), it.GetCurrentText()}, "|")
					}
				}
			}
		}
	}
	if got != "country|国家 / 地区|GB,US|英国、美国" {
		t.Errorf("明细应点出哪一项、现在是什么, 实际 %q", got)
	}

	saved, err := api.SaveWork(ctx, change(1, "country", "GB,US", "JP"))
	if err != nil || saved.Msg.GetOutcome().GetChanged() != 1 {
		t.Fatalf("应存上: %v %v", saved, err)
	}
	form, err := api.GetWorkForm(ctx, withPerms(&adminv1.GetWorkFormRequest{MediaType: "movie", MediaId: 1}, "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range form.Msg.GetFields() {
		if f.GetField().GetKind() == adminv1.FieldKind_FIELD_KIND_UNSPECIFIED {
			t.Errorf("%s 没有说是什么形式", f.GetField().GetKey())
		}
		if f.GetField().GetKey() == "country" && (f.GetValue() != "JP" || len(f.GetField().GetOptions()) < 200) {
			t.Errorf("地区应是 JP 且带全部选项: %q %d", f.GetValue(), len(f.GetField().GetOptions()))
		}
	}
	page, err := api.ListWorks(ctx, withPerms(&adminv1.ListWorksRequest{ScopeTypes: []string{"movie"}, Page: 1}, "*"))
	if err != nil || page.Msg.GetEditLimit() != workEditLimit {
		t.Errorf("作品页应带一次最多改多少部: %v", err)
	}
	selection, err := api.ListWorkSelection(ctx, withPerms(&adminv1.ListWorkSelectionRequest{Filter: &adminv1.ListWorksRequest{ScopeTypes: []string{"movie"}}}, "*"))
	if err != nil || len(selection.Msg.GetItems()) != 2 {
		t.Errorf("清单应有 2 部: %v %v", selection, err)
	}
	if _, err := api.ListWorkSelection(ctx, withPerms(&adminv1.ListWorkSelectionRequest{}, "*")); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("没给条件应回 InvalidArgument, 实际 %v", err)
	}
	bulk, err := api.GetBulkForm(ctx, withPerms(&adminv1.GetBulkFormRequest{MediaType: "movie", MediaIds: []int64{1, 2}}, "*"))
	if err != nil || bulk.Msg.GetCount() != 2 || len(bulk.Msg.GetSamples()) != 2 {
		t.Errorf("批量表单: %v %v", bulk, err)
	}
	many, err := api.SaveWorks(ctx, asActor(&adminv1.SaveWorksRequest{MediaType: "movie", MediaIds: []int64{1, 2}, Fill: &adminv1.FillField{Key: "language", Value: "ja"}}))
	if err != nil || many.Msg.GetOutcome().GetChanged() != 1 || many.Msg.GetOutcome().GetUnchanged() != 1 {
		t.Errorf("批量保存: %v %v", many, err)
	}
}

// 改完清哪一类的缓存、清不掉时说多久: 没有缓存的类型与没配 Redis 时都没有要清的。
func Test改完清缓存(t *testing.T) {
	key := cache.OptsKey("uraanime", "used_makers")
	table := func(name string) mediaTable {
		mt, err := lookupMediaTable(name)
		if err != nil {
			t.Fatal(err)
		}
		return mt
	}
	c := &prefixCache{keys: []string{key}}
	if got := NewService(nil, c, true, time.Hour).RefreshMediaCache(context.Background(), table("ura_anime")); got != 0 || len(c.deleted) != 1 || !strings.HasPrefix(key, c.deleted[0]) {
		t.Errorf("应清掉里番的缓存: %v %v", got, c.deleted)
	}
	for _, name := range []string{"album", "voice"} {
		c := &prefixCache{keys: []string{key}}
		if got := NewService(nil, c, true, time.Hour).RefreshMediaCache(context.Background(), table(name)); got != 0 || len(c.deleted) != 0 {
			t.Errorf("%s 没有查询缓存, 不该清: %v %v", name, got, c.deleted)
		}
	}
	if got := NewService(nil, &downCache{}, true, time.Hour).RefreshMediaCache(context.Background(), table("anime")); got != time.Hour {
		t.Errorf("清不掉时应说要过多久, 实际 %v", got)
	}
	if got := NewService(nil, &downCache{}, false, time.Hour).RefreshMediaCache(context.Background(), table("anime")); got != 0 {
		t.Errorf("没配 Redis 时没有缓存, 实际 %v", got)
	}
	// 资料已经提交, 浏览器这时走了也要清完
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	watch := &contextCache{}
	if got := NewService(nil, watch, true, time.Hour).RefreshMediaCache(gone, table("anime")); got != 0 || watch.err != nil || !watch.limited {
		t.Errorf("请求取消了也要清, 且要有时限: %v %v %v", got, watch.err, watch.limited)
	}
}

// contextCache 记下清的时候 ctx 还能不能用、有没有时限。
type contextCache struct {
	prefixCache
	err     error
	limited bool
}

func (c *contextCache) DeleteByPrefix(ctx context.Context, _ string) (int, error) {
	c.err = ctx.Err()
	_, c.limited = ctx.Deadline()
	return 0, ctx.Err()
}
