package admin

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
)

// 每一类统计哪几项资料: 表里没有的列不统计, 喊麦由 GapExempt 排除。
// 新加一类时要在这里写明它统计哪几项。
func TestMissingCondition_每类统计哪几项(t *testing.T) {
	want := map[string][]metadataField{
		"anime": metadataFields, "drama": metadataFields, "movie": metadataFields,
		"ura_anime": metadataFields, "threed": metadataFields, "clip": metadataFields,
		"av":    {fieldTags, fieldReleaseDate, fieldCover},
		"album": {fieldDescription, fieldReleaseDate, fieldCover},
		"voice": {fieldTags, fieldDescription},
	}
	for _, mt := range mediaTables {
		var got []metadataField
		for _, f := range metadataFields {
			if cond, ok := missingCondition(mt, f); ok && cond != "" {
				got = append(got, f)
			}
		}
		if len(got) != len(want[mt.Type]) {
			t.Errorf("%s 统计 %v, 期望 %v", mt.Type, got, want[mt.Type])
			continue
		}
		for i := range got {
			if got[i] != want[mt.Type][i] {
				t.Errorf("%s 统计 %v, 期望 %v", mt.Type, got, want[mt.Type])
			}
		}
	}
	if _, ok := missingCondition(mediaTables[0], "没有这一项"); ok {
		t.Error("不认识的字段不该给出条件")
	}
}

// 窗口与月初按站点时区算: 同一时刻在 UTC 还是前一天 / 上个月。
func TestSiteDay_按站点时区(t *testing.T) {
	now := time.Date(2031, 2, 28, 15, 30, 0, 0, time.UTC) // 站点时区 2031-03-01 00:30
	w := lastDays(now, 2)
	if got := w.dates(); len(got) != 2 || got[0] != "2031-02-28" || got[1] != "2031-03-01" {
		t.Errorf("近 2 天应是 02-28 与 03-01, 实际 %v", got)
	}
	if from, to := siteWallTime(w.From), siteWallTime(w.To); from != "2031-02-28 00:00:00" || to != "2031-03-02 00:00:00" {
		t.Errorf("窗口应是 [02-28 00:00, 03-02 00:00), 实际 [%s, %s)", from, to)
	}
	month := startOfMonth(now)
	if got := siteWallTime(month); got != "2031-03-01 00:00:00" {
		t.Errorf("月初应是 2031-03-01, 实际 %s", got)
	}
	if got := (mediaTable{}).createdAtWallTime(month); got != "2031-02-28 15:00:00" {
		t.Errorf("datetime 列应按 UTC 墙上时间比较, 实际 %s", got)
	}
	if got := (mediaTable{CreatedAtIsTimestamp: true}).createdAtWallTime(month); got != "2031-03-01 00:00:00" {
		t.Errorf("timestamp 列应按会话时区比较, 实际 %s", got)
	}
}

// 两个新 RPC 都要过 requireAdmin (网关门禁配错时的第二道), 且在碰数据库之前就拒绝 (reports 为 nil 也不崩)。
func TestReportAPI_没有权限拒绝(t *testing.T) {
	api := NewAPI(nil, nil, nil, nil, nil)
	for _, perms := range []string{"", "content:adult"} {
		o := connect.NewRequest(&adminv1.GetOverviewRequest{RecentAdditionTypes: []string{"anime"}})
		o.Header().Set(MetadataKeyPermissions, perms)
		if _, err := api.GetOverview(context.Background(), o); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("permissions=%q: 总览应拒绝, 实际 %v", perms, err)
		}
		w := connect.NewRequest(&adminv1.GetWatchReportRequest{})
		w.Header().Set(MetadataKeyPermissions, perms)
		if _, err := api.GetWatchReport(context.Background(), w); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("permissions=%q: 观看应拒绝, 实际 %v", perms, err)
		}
	}
}

// 参数错误回 InvalidArgument, 不是 500。
func TestReportAPI_参数错误(t *testing.T) {
	api := NewAPI(nil, NewReportService(nil, nil, testCDN), nil, nil, nil)
	o := connect.NewRequest(&adminv1.GetOverviewRequest{})
	o.Header().Set(MetadataKeyPermissions, "*")
	if _, err := api.GetOverview(context.Background(), o); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("没点名类型应回 InvalidArgument, 实际 %v", err)
	}
	w := connect.NewRequest(&adminv1.GetWatchReportRequest{Days: 45})
	w.Header().Set(MetadataKeyPermissions, "*")
	if _, err := api.GetWatchReport(context.Background(), w); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("45 天应回 InvalidArgument, 实际 %v", err)
	}
}
