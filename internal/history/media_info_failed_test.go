package history

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
)

// animeOnlyMedia 动画只剩 1 号 (其余已从片库删掉), 其它类型整类取不到。
type animeOnlyMedia struct{}

func (animeOnlyMedia) BatchGetByType(_ context.Context, mt string, _ []int64) (map[int64]*client.MediaInfo, error) {
	if mt != "anime" {
		return nil, errors.New("media 挂了")
	}
	return map[int64]*client.MediaInfo{1: {ID: 1, MediaType: mt, Title: "T"}}, nil
}

// entryLog 某一天看过这几部。
type entryLog struct {
	fakeLog
	entries []DayEntry
}

func (l *entryLog) DaysInRange(context.Context, binuuid.ID, string, string, string, []string) ([]DayStat, error) {
	return []DayStat{{Date: "2026-01-02"}}, nil
}
func (l *entryLog) EntriesInRange(context.Context, binuuid.ID, string, string, string, []string) ([]DayEntry, error) {
	return l.entries, nil
}

// carrier 带作品信息的一条 (列表项 / 日记条目)。
type carrier interface {
	GetMediaType() string
	GetMediaId() int64
	GetMediaInfo() *historyv1.MediaInfo
	GetMediaInfoFailed() bool
}

// 历史列表、单条进度、日记都照常返回, 但说清每一条为什么没有作品信息: 没取到 / 作品已经不在库里。
func Test作品信息_没取到与已删分开(t *testing.T) {
	ctx, user := context.Background(), uid(t)
	works := []struct {
		mt           string
		id           int64
		info, failed bool
	}{{"anime", 1, true, false}, {"anime", 2, false, false}, {"drama", 3, false, true}}

	log := &entryLog{}
	svc := NewService(newMemRepo(), animeOnlyMedia{}, log)
	for _, w := range works {
		if _, err := svc.UpdateProgress(ctx, user, w.mt, w.id, 1, 10, 100); err != nil {
			t.Fatal(err)
		}
		log.entries = append(log.entries, DayEntry{Date: "2026-01-02", MediaType: w.mt, MediaID: w.id})
	}
	api := NewAPI(svc)
	check := func(where string, got carrier) {
		t.Helper()
		for _, w := range works {
			if got.GetMediaType() == w.mt && got.GetMediaId() == w.id {
				if (got.GetMediaInfo() != nil) != w.info || got.GetMediaInfoFailed() != w.failed {
					t.Errorf("%s %s/%d: 应为 有信息=%v 没取到=%v, 实际 %v / %v", where, w.mt, w.id, w.info, w.failed, got.GetMediaInfo() != nil, got.GetMediaInfoFailed())
				}
				return
			}
		}
		t.Errorf("%s: 不认识的条目 %s/%d", where, got.GetMediaType(), got.GetMediaId())
	}

	list, err := api.List(ctx, asUser(user, &historyv1.ListRequest{}))
	if err != nil || len(list.Msg.GetPage().GetItems()) != len(works) {
		t.Fatalf("列表应有 %d 条, 实际 %v err=%v", len(works), list, err)
	}
	for _, it := range list.Msg.GetPage().GetItems() {
		check("列表", it)
	}
	for _, w := range works {
		r, err := api.GetProgress(ctx, asUser(user, &historyv1.GetProgressRequest{MediaType: w.mt, MediaId: w.id}))
		if err != nil {
			t.Fatal(err)
		}
		check("进度", r.Msg.GetItem())
	}
	diary, err := api.DiaryByMonth(ctx, asUser(user, &historyv1.DiaryByMonthRequest{Month: "2026-01"}))
	if err != nil || len(diary.Msg.GetDays()) != 1 || len(diary.Msg.GetDays()[0].GetEntries()) != len(works) {
		t.Fatalf("日记应有 1 天 %d 条, 实际 %v err=%v", len(works), diary, err)
	}
	for _, e := range diary.Msg.GetDays()[0].GetEntries() {
		check("日记", e)
	}
}

func asUser[T any](user binuuid.ID, msg *T) *connect.Request[T] {
	r := connect.NewRequest(msg)
	r.Header().Set(MetadataKeyUserID, user.String())
	return r
}
