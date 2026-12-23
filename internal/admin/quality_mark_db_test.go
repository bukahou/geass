package admin

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/gormdb"
	"github.com/bukahou/geass/pkg/identity"
)

var (
	markActor  = binuuid.ID{15: 0x01}
	otherActor = binuuid.ID{15: 0x02}
)

// issueLines media_issues 的全部行, 写成一行一条好比对。
func issueLines(t *testing.T, db *gorm.DB) string {
	t.Helper()
	var lines []string
	if err := db.Raw(`SELECT CONCAT_WS(' ', media_type, media_id, issue_type, CONCAT('blocking=', blocking), COALESCE(resolution,'未解决'), detected_by,
		DATE_FORMAT(detected_at,'%m-%d %H:%i'), COALESCE(DATE_FORMAT(resolved_at,'%m-%d %H:%i'),'-'), COALESCE(detail,''))
		FROM media_issues ORDER BY media_type, media_id, issue_type, id`).Scan(&lines).Error; err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

type operationLine struct {
	Operation, Actor, Action, Target, Before, After, At string
}

func operations(t *testing.T, db *gorm.DB) []operationLine {
	t.Helper()
	var out []operationLine
	if err := db.Raw(`SELECT HEX(operation_id) AS operation, HEX(actor_id) AS actor, action, CONCAT(target_type,':',target_id) AS target,
		JSON_UNQUOTE(JSON_EXTRACT(before_state,'$.mark')) AS ` + "`before`" + `, JSON_UNQUOTE(JSON_EXTRACT(after_state,'$.mark')) AS ` + "`after`" + `,
		DATE_FORMAT(created_at,'%Y-%m-%d %H:%i:%s') AS at FROM admin_operations ORDER BY id`).Scan(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

func setMarks(t *testing.T, svc *QualityService, mark qualityMark, refs ...workRef) MarkResult {
	t.Helper()
	got, err := svc.SetMarks(context.Background(), markActor, mark, refs)
	if err != nil {
		t.Fatalf("标 %s: %v", mark, err)
	}
	return got
}

// 标、重复点、改标、撤销、撤销后再标: 每一步库里那一行与操作记录都对, 别的问题的行自始至终不动。
func TestDB_标记_一步步(t *testing.T) {
	db, svc := openQualityDB(t)
	insertWorks(t, db, "ura_anime", 1, 2)
	ref := workRef{"ura_anime", 1}
	const other = "ura_anime 1 hls_missing blocking=1 已修好 manual 02-01 00:00 02-02 00:00 原来的说明"
	mustExec(t, db, measureRow("ura_anime", 1, 1, 1280, 720, 4000, 1000), measureRow("ura_anime", 2, 1, 1280, 720, 4000, 1000),
		"UPDATE ura_anime SET source_bitrate_k = 1655 WHERE id = 1",
		"INSERT INTO media_issues (media_type, media_id, issue_type, blocking, detail, detected_by, detected_at, resolved_at, resolution) VALUES ('ura_anime',1,'hls_missing',1,'原来的说明','manual','2031-02-01','2031-02-02','已修好')")
	const numbers = `{"width":1280,"height":720,"bitrate_k":4000,"source_bitrate_k":1655,"seconds":1000}`
	at := reportNow
	svc.now = func() time.Time { return at }

	for i, step := range []struct {
		mark    qualityMark
		changed int32
		row     string // 画质标记的那一行; 空 = 没有
		before  string // 操作记录里改之前; 空 = 不该有新记录
	}{
		{markReplace, 1, "ura_anime 1 low_quality blocking=0 未解决 admin_console 03-10 12:00 - " + numbers, "none"},
		{markReplace, 0, "ura_anime 1 low_quality blocking=0 未解决 admin_console 03-10 12:00 - " + numbers, ""},
		{markAccepted, 1, "ura_anime 1 low_quality blocking=0 accepted admin_console 03-10 12:02 03-10 12:02 " + numbers, "replace"},
		{markAccepted, 0, "ura_anime 1 low_quality blocking=0 accepted admin_console 03-10 12:02 03-10 12:02 " + numbers, ""},
		{markReplace, 1, "ura_anime 1 low_quality blocking=0 未解决 admin_console 03-10 12:04 - " + numbers, "accepted"},
		{markNone, 1, "", "replace"},
		{markNone, 0, "", ""},
		{markAccepted, 1, "ura_anime 1 low_quality blocking=0 accepted admin_console 03-10 12:07 03-10 12:07 " + numbers, "none"},
		{markNone, 1, "", "accepted"},
	} {
		had := len(operations(t, db))
		at = reportNow.Add(time.Duration(i) * time.Minute)
		if got := setMarks(t, svc, step.mark, ref); got != (MarkResult{step.changed, 1 - step.changed}) {
			t.Errorf("第 %d 步 %s: 改了 / 没变应为 %d / %d, 实际 %+v", i+1, step.mark, step.changed, 1-step.changed, got)
		}
		if got := quality(t, svc, ref).mark(); got != step.mark {
			t.Errorf("第 %d 步之后应是 %s, 实际 %s", i+1, step.mark, got)
		}
		want := other
		if step.row != "" {
			want += "\n" + step.row
		}
		if got := issueLines(t, db); got != want {
			t.Errorf("第 %d 步 %s 之后库里应为\n%s\n实际\n%s", i+1, step.mark, want, got)
		}
		ops := operations(t, db)[had:]
		if step.before == "" {
			if len(ops) != 0 {
				t.Errorf("第 %d 步没有改动, 不该有操作记录: %+v", i+1, ops)
			}
			continue
		}
		if len(ops) != 1 || ops[0].Actor != "00000000000000000000000000000001" || ops[0].Action != "quality.mark" || ops[0].Target != "ura_anime:1" ||
			ops[0].Before != step.before || ops[0].After != string(step.mark) || ops[0].At != at.Format(wallTimeLayout) {
			t.Errorf("第 %d 步的操作记录不对: %+v", i+1, ops)
		}
	}
}

// 批量: 同一次操作的各行同一个编号, 已经是这个标记的不记; 写了两遍的当一遍。
func TestDB_标记_批量(t *testing.T) {
	db, svc := openQualityDB(t)
	insertQualityLibrary(t, db) // av:2 ura_anime:2 已经要换源, anime:3 ura_anime:3 已经就这样
	refs := []workRef{{"av", 2}, {"anime", 3}, {"voice", 1}, {"movie", 1}, {"voice", 1}}
	if got := setMarks(t, svc, markReplace, refs...); got != (MarkResult{3, 1}) {
		t.Errorf("应改 3 部、1 部原来就是, 实际 %+v", got)
	}
	ops := operations(t, db)
	var lines []string
	for _, op := range ops {
		lines = append(lines, op.Target+" "+op.Before)
		if op.Operation != ops[0].Operation || op.Operation == strings.Repeat("0", 32) {
			t.Errorf("同一次操作的编号应相同: %+v", ops)
		}
	}
	if got := strings.Join(lines, ", "); got != "anime:3 accepted, movie:1 none, voice:1 none" {
		t.Errorf("操作记录应是改到的三部, 实际 %s", got)
	}
	_, page := listQuality(t, svc, QualityQuery{State: qualityReplace})
	if page.Total != 5 {
		t.Errorf("要换源应有 5 部, 实际 %d", page.Total)
	}
	if got := setMarks(t, svc, markNone, refs...); got != (MarkResult{4, 0}) || len(operations(t, db)) != 7 {
		t.Errorf("撤销应改 4 部, 实际 %+v, 操作记录 %d 条", got, len(operations(t, db)))
	}
}

// 不是后台写的画质行: 未解决的算「要换源」(明细是人写的话也不出错), 在别处解决了的只是历史 —— 不算标记, 改标时也不删它。
func TestDB_标记_别处写的行(t *testing.T) {
	db, svc := openQualityDB(t)
	insertWorks(t, db, "av", 1, 2)
	const history = "av 1 low_quality blocking=0 重新转码 manual 02-01 00:00 02-02 00:00 画面发糊"
	mustExec(t, db, measureRow("av", 1, 1, 1280, 720, 900, 1400), measureRow("av", 2, 1, 1280, 720, 900, 1400),
		"INSERT INTO media_issues (media_type, media_id, issue_type, blocking, detail, detected_by, detected_at, resolved_at, resolution) VALUES ('av',1,'low_quality',0,'画面发糊','manual','2031-02-01','2031-02-02','重新转码')",
		"INSERT INTO media_issues (media_type, media_id, issue_type, blocking, detail, detected_by, detected_at) VALUES ('av',2,'low_quality',0,'画面发糊','manual','2031-03-05')")
	if got := quality(t, svc, workRef{"av", 1}).mark(); got != markNone {
		t.Errorf("在别处解决了的不是标记, 实际 %s", got)
	}
	if got := quality(t, svc, workRef{"av", 2}).mark(); got != markReplace {
		t.Errorf("未解决的应算要换源, 实际 %s", got)
	}
	setMarks(t, svc, markAccepted, workRef{"av", 1})
	if got := issueLines(t, db); !strings.HasPrefix(got, history+"\nav 1 low_quality blocking=0 accepted admin_console") {
		t.Errorf("历史那一行应还在, 实际\n%s", got)
	}
	setMarks(t, svc, markNone, workRef{"av", 1}, workRef{"av", 2})
	if got := issueLines(t, db); got != history {
		t.Errorf("撤销之后只剩历史那一行, 实际\n%s", got)
	}
}

// 有一部标不了: 一部都不标、一条都不记, 错误里点名是哪几部。
func TestDB_标记_有一部不成立就整体不生效(t *testing.T) {
	db, svc := openQualityDB(t)
	insertQualityLibrary(t, db)
	before := issueLines(t, db)
	good := workRef{"av", 1}
	many := make([]workRef, 0, 8)
	for id := range int64(7) {
		many = append(many, workRef{"av", 900 + id})
	}
	for name, tc := range map[string]struct {
		refs []workRef
		want string
	}{
		"不在片库":  {[]workRef{good, {"anime", 999}}, "一部都没有标：anime:999 不在片库里"},
		"还没量":   {[]workRef{good, {"anime", 4}}, "一部都没有标：anime:4 还没量过"},
		"音乐":    {[]workRef{good, {"album", 1}}, "一部都没有标：album:1 这一类不看画质"},
		"不认识的类": {[]workRef{good, {"song", 1}}, "一部都没有标：song:1 不认识的类型"},
		"编号 0":  {[]workRef{good, {"av", 0}}, "一部都没有标：av:0 不在片库里"},
		"好几部":   {append(many, good), "一部都没有标：av:900 不在片库里；av:901 不在片库里；av:902 不在片库里；av:903 不在片库里；av:904 不在片库里；还有 2 部"},
		"一部没给":  {nil, "没有选作品"},
	} {
		_, err := svc.SetMarks(context.Background(), markActor, markAccepted, tc.refs)
		var invalid invalidQueryError
		if !errors.As(err, &invalid) || err.Error() != tc.want {
			t.Errorf("%s: 应报 %q, 实际 %v", name, tc.want, err)
		}
	}
	tooMany := make([]workRef, qualityMarkLimit+1)
	for i := range tooMany {
		tooMany[i] = workRef{"av", int64(i + 1)}
	}
	if _, err := svc.SetMarks(context.Background(), markActor, markAccepted, tooMany); err == nil || !strings.Contains(err.Error(), "一次最多标 500 部") {
		t.Errorf("超过上限应拒绝, 实际 %v", err)
	}
	if got := issueLines(t, db); got != before {
		t.Errorf("一部都不该标上:\n%s", got)
	}
	if ops := operations(t, db); len(ops) != 0 {
		t.Errorf("不该有操作记录: %+v", ops)
	}
}

// 标过之后量到的数没了 (重新入库还没量完): 不能再标, 但要能撤销。
func TestDB_标记_没有数了也能撤销(t *testing.T) {
	db, svc := openQualityDB(t)
	insertQualityLibrary(t, db)
	mustExec(t, db, "DELETE FROM media_quality WHERE media_type = 'av' AND media_id = 2") // av:2 标着要换源
	if _, err := svc.SetMarks(context.Background(), markActor, markAccepted, []workRef{{"av", 2}}); err == nil {
		t.Error("还没量的不能标")
	}
	if got := setMarks(t, svc, markNone, workRef{"av", 2}); got != (MarkResult{1, 0}) {
		t.Errorf("应能撤销, 实际 %+v", got)
	}
}

// 操作记录写不进去时, 标记也要一起回滚。
func TestDB_标记_与操作记录同一个事务(t *testing.T) {
	db, svc := openQualityDB(t)
	insertQualityLibrary(t, db)
	before := issueLines(t, db)
	mustExec(t, db, "DROP TABLE admin_operations")
	if _, err := svc.SetMarks(context.Background(), markActor, markReplace, []workRef{{"av", 1}}); err == nil {
		t.Fatal("记不了操作就不该成功")
	}
	if got := issueLines(t, db); got != before {
		t.Errorf("标记应一起回滚:\n%s", got)
	}
}

// 上限那么多部一次标完: 语句没有超过数据库的限制。
func TestDB_标记_一次标到上限(t *testing.T) {
	db, svc := openQualityDB(t)
	var (
		refs  []workRef
		rows  []string
		sizes []string
	)
	for id := 1; id <= qualityMarkLimit; id++ {
		refs = append(refs, workRef{"av", int64(id)})
		rows = append(rows, fmt.Sprintf("(%d,'X-%d','标题','某人','','/av/%d/')", id, id, id))
		sizes = append(sizes, fmt.Sprintf("('av',%d,1,1280,720,900,1400,'%s')", id, measuredAt))
	}
	mustExec(t, db, "INSERT INTO av (id, code, title, actress, cover_url, media_folder) VALUES "+strings.Join(rows, ","),
		"INSERT INTO media_quality (media_type, media_id, episode, width, height, bitrate_k, duration_s, measured_at) VALUES "+strings.Join(sizes, ","))
	if got := setMarks(t, svc, markReplace, refs...); got.Changed != qualityMarkLimit {
		t.Errorf("应标 %d 部, 实际 %+v", qualityMarkLimit, got)
	}
	if _, page := listQuality(t, svc, QualityQuery{State: qualityReplace}); page.Total != qualityMarkLimit || len(operations(t, db)) != qualityMarkLimit {
		t.Errorf("要换源 %d 部, 操作记录 %d 条", page.Total, len(operations(t, db)))
	}
}

// openSameDB 另开一个连接池连到同一个隔离库 (隔离库的池子只有一条连接)。user 为空 = 原来的账号。
func openSameDB(t *testing.T, db *gorm.DB, user, password string) *gorm.DB {
	t.Helper()
	cfg, err := mysqldriver.ParseDSN(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Raw("SELECT DATABASE()").Scan(&cfg.DBName).Error; err != nil {
		t.Fatal(err)
	}
	if user != "" {
		cfg.User, cfg.Passwd = user, password
	}
	out, closeDB, err := gormdb.NewGormDB(cfg.FormatDSN(), gormdb.ForTests(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeDB)
	return out
}

func sameServiceOn(db *gorm.DB) *QualityService {
	repo := NewRepository(db)
	svc := NewQualityService(repo, NewWorkService(repo, testCDN))
	svc.now = func() time.Time { return reportNow } // 比造数里量的时间晚, 标记才有效
	return svc
}

// 两个人同时标有重叠的一批: 都成功, 每部最后只剩一个标记, 操作记录一条接一条对得上 (后一条的改前 = 前一条的改后)。
func TestDB_标记_两个人同时标(t *testing.T) {
	db, svc := openQualityDB(t)
	var refs []workRef
	for id := range int64(12) {
		insertSample(t, db, sampleWork{mediaType: "av", id: id + 1, addedAt: reportNow})
		mustExec(t, db, measureRow("av", int(id+1), 1, 1280, 720, 1000, 1400))
		refs = append(refs, workRef{"av", id + 1})
	}
	people := []struct {
		svc   *QualityService
		actor binuuid.ID
	}{{sameServiceOn(openSameDB(t, db, "", "")), markActor}, {sameServiceOn(openSameDB(t, db, "", "")), otherActor}}
	marks := []qualityMark{markReplace, markAccepted, markNone}

	var wg sync.WaitGroup
	for i, person := range people {
		wg.Go(func() {
			random := rand.New(rand.NewPCG(uint64(i), 7))
			for range 15 {
				batch := make([]workRef, 0, 8)
				for _, k := range random.Perm(len(refs))[:8] {
					batch = append(batch, refs[k])
				}
				if _, err := person.svc.SetMarks(context.Background(), person.actor, marks[random.IntN(len(marks))], batch); err != nil {
					t.Errorf("第 %d 个人: %v", i+1, err)
				}
			}
		})
	}
	wg.Wait()

	last := map[string]string{}
	actors := map[string]bool{}
	for _, op := range operations(t, db) {
		actors[op.Actor] = true
		if want := last[op.Target]; want != "" && want != op.Before || want == "" && op.Before != "none" {
			t.Errorf("%s: 改前是 %s, 而上一条改成了 %q", op.Target, op.Before, want)
		}
		last[op.Target] = op.After
	}
	if len(actors) != 2 {
		t.Fatalf("对照失效: 两个人都该标到过, 实际 %v", actors)
	}
	for _, ref := range refs {
		var n int64
		if err := db.Raw("SELECT COUNT(*) FROM media_issues WHERE media_type = ? AND media_id = ?", ref.MediaType, ref.ID).Scan(&n).Error; err != nil {
			t.Fatal(err)
		}
		mark := quality(t, svc, ref).mark()
		if want := last[ref.String()]; want != "" && string(mark) != want || n > 1 || (mark == markNone) != (n == 0) {
			t.Errorf("%s: 最后应是 %q 且至多一行, 实际 %s, %d 行", ref, want, mark, n)
		}
	}
}

// 前一个人标完还没提交时, 后一个人标同一部: 要等前一个提交, 再在它的结果上改 —— 不能两边都当成「原来没标过」各留一行。
func TestDB_标记_后一个等前一个(t *testing.T) {
	db, _ := openQualityDB(t)
	insertWorks(t, db, "av", 1)
	mustExec(t, db, measureRow("av", 1, 1, 1280, 720, 1000, 1400))
	ref := workRef{"av", 1}
	first, second := sameServiceOn(openSameDB(t, db, "", "")), sameServiceOn(openSameDB(t, db, "", ""))
	var waited atomic.Bool
	second.now = func() time.Time {
		if waited.Load() {
			return reportNow.Add(10 * time.Second)
		}
		return reportNow.Add(-10 * time.Second)
	}

	works, err := first.markable(context.Background(), []workRef{ref}, markAccepted)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	err = first.repo.inTransaction(context.Background(), func(tx *Repository) error {
		batch := operationBatch{ID: binuuid.MustNew(), Actor: markActor, Action: qualityMarkAction}
		if err := tx.applyQualityMark(context.Background(), &batch, markAccepted, []workRef{ref}, works, first.now); err != nil {
			return err
		}
		go func() {
			_, err := second.SetMarks(context.Background(), otherActor, markReplace, []workRef{ref})
			done <- err
		}()
		select {
		case err := <-done:
			t.Errorf("前一个还没提交, 后一个就标完了 (%v)", err)
			done <- err
		case <-time.After(400 * time.Millisecond):
		}
		waited.Store(true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ops := operations(t, db)
	if len(ops) != 2 || ops[1].Before != "accepted" || ops[1].After != "replace" {
		t.Errorf("后一个应接在前一个后面: %+v", ops)
	}
	if len(ops) == 2 && ops[1].At <= ops[0].At {
		t.Errorf("后一个记的时间要晚于前一个 (等到了才算), 实际 %s 与 %s", ops[0].At, ops[1].At)
	}
	if got := issueLines(t, db); strings.Count(got, "low_quality") != 1 || !strings.Contains(got, "未解决") {
		t.Errorf("最后只剩「要换源」一行, 实际\n%s", got)
	}
}

// 连库账号只有读的权限: 看得了、标不了, 报清楚, 不能显示成功。
func TestDB_标记_账号没有写权限(t *testing.T) {
	db, _ := openQualityDB(t)
	insertQualityLibrary(t, db)
	const user, password = "geass_test_reader", "reader-only"
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, "DROP USER IF EXISTS "+user, "CREATE USER "+user+" IDENTIFIED BY '"+password+"'", "GRANT SELECT ON `"+name+"`.* TO "+user)
	t.Cleanup(func() { mustExec(t, db, "DROP USER IF EXISTS "+user) })

	reader := sameServiceOn(openSameDB(t, db, user, password))
	before := issueLines(t, db)
	if _, page := listQuality(t, reader, QualityQuery{}); page.Total == 0 {
		t.Fatal("对照失效: 只读账号应看得到画质页")
	}
	api := NewAPI(nil, nil, nil, reader)
	req := markRequest(adminv1.QualityMark_QUALITY_MARK_REPLACE, "av", 1)
	if _, err := api.SetQualityMarks(context.Background(), req); connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "没有写权限") {
		t.Errorf("应回 FailedPrecondition 并说清没有写权限, 实际 %v", err)
	}
	if got := issueLines(t, db); got != before {
		t.Errorf("什么都不该写进去:\n%s", got)
	}
}

func markRequest(mark adminv1.QualityMark, mediaType string, id int64) *connect.Request[adminv1.SetQualityMarksRequest] {
	req := withPerms(&adminv1.SetQualityMarksRequest{Mark: mark, Works: []*adminv1.WorkRef{{MediaType: mediaType, MediaId: id}}}, "user:manage")
	req.Header().Set(identity.HeaderUserID, markActor.String())
	return req
}

// 权限、身份、参数都在碰数据库之前判断 (service 的 repo 为 nil)。
func TestQualityAPI_拒绝(t *testing.T) {
	ctx := context.Background()
	for _, perms := range []string{"", "content:adult", "content:manage"} {
		api := NewAPI(nil, nil, nil, nil)
		calls := map[string]error{}
		_, calls["列表"] = api.ListQuality(ctx, withPerms(&adminv1.ListQualityRequest{}, perms))
		_, calls["选中全部"] = api.ListQualitySelection(ctx, withPerms(&adminv1.ListQualitySelectionRequest{}, perms))
		_, calls["标记"] = api.SetQualityMarks(ctx, withPerms(&adminv1.SetQualityMarksRequest{}, perms))
		for name, err := range calls {
			if connect.CodeOf(err) != connect.CodePermissionDenied {
				t.Errorf("permissions=%q: %s应拒绝, 实际 %v", perms, name, err)
			}
		}
	}
	api := NewAPI(nil, nil, nil, NewQualityService(nil, nil))
	noUser := markRequest(adminv1.QualityMark_QUALITY_MARK_REPLACE, "av", 1)
	noUser.Header().Del(identity.HeaderUserID)
	if _, err := api.SetQualityMarks(ctx, noUser); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("不知道是谁就不能标, 实际 %v", err)
	}
	for name, mark := range map[string]adminv1.QualityMark{"没给标记": 0, "不认识的标记": 99} {
		if _, err := api.SetQualityMarks(ctx, markRequest(mark, "av", 1)); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s应回 InvalidArgument, 实际 %v", name, err)
		}
	}
	line := int32(1)
	for name, f := range map[string]*adminv1.QualityFilter{
		"不认识的一栏":  {State: 99},
		"不认识的排序":  {Sort: 99},
		"不认识的清晰度": {LowReason: 99},
		"线超出范围":   {BitrateLineK: &line},
	} {
		if _, err := api.ListQuality(ctx, withPerms(&adminv1.ListQualityRequest{Filter: f, Page: 1}, "*")); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 列表应回 InvalidArgument, 实际 %v", name, err)
		}
		if _, err := api.ListQualitySelection(ctx, withPerms(&adminv1.ListQualitySelectionRequest{Filter: f}, "*")); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 选中全部应回 InvalidArgument, 实际 %v", name, err)
		}
	}
}
