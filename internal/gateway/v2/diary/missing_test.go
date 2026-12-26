package diary

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

type fixedDiary struct {
	historyv1connect.HistoryServiceClient
	days []*historyv1.DiaryDay
}

func (f fixedDiary) DiaryByMonth(context.Context, *connect.Request[historyv1.DiaryByMonthRequest]) (*connect.Response[historyv1.DiaryByMonthResponse], error) {
	return connect.NewResponse(&historyv1.DiaryByMonthResponse{Days: f.days}), nil
}

// 日记: 没取到作品信息的条目照出, 说明这个月一共缺几部 (隔天再看的同一部只算一次);
// 全都没取到也不报错 —— 哪天看了什么、多久仍然是对的。作品已删的不算没取到。
func Test日记_没取到的说缺几部(t *testing.T) {
	entry := func(mt string, id int64, failed bool) *historyv1.DiaryEntry {
		return &historyv1.DiaryEntry{MediaType: mt, MediaId: id, MediaInfoFailed: failed}
	}
	for _, c := range []struct {
		name    string
		entries [][]*historyv1.DiaryEntry
		want    string
	}{
		{"同一部隔天再看只算一次", [][]*historyv1.DiaryEntry{{entry("anime", 1, true), entry("anime", 2, true)}, {entry("anime", 1, true)}}, `"missing":[{"count":2,"domain":"public","kind":"items","mediaType":"anime"}]`},
		{"作品已删", [][]*historyv1.DiaryEntry{{entry("anime", 1, false)}}, ""},
	} {
		var days []*historyv1.DiaryDay
		total := 0
		for i, es := range c.entries {
			days = append(days, &historyv1.DiaryDay{Date: "2026-01-0" + string(rune('1'+i)), Entries: es})
			total += len(es)
		}
		r, err := NewHandler(fixedDiary{days: days}).GetDiary(context.Background(), api.GetDiaryRequestObject{Params: api.GetDiaryParams{Month: "2026-01"}})
		if err != nil {
			t.Fatalf("%s: 日记不该失败: %v", c.name, err)
		}
		b, _ := json.Marshal(r)
		if got := strings.Count(string(b), `"mediaId"`); got != total {
			t.Errorf("%s: 条目应都在 (%d 条), 实际 %d", c.name, total, got)
		}
		if has := strings.Contains(string(b), "missing"); has != (c.want != "") || !strings.Contains(string(b), c.want) {
			t.Errorf("%s: 应有 %q, 实际 %s", c.name, c.want, b)
		}
	}
}
