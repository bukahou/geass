package history

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	api "github.com/bukahou/geass/gen/openapi"
)

type fixedHistory struct {
	historyv1connect.HistoryServiceClient
	items []*historyv1.HistoryItem
}

func (f fixedHistory) List(context.Context, *connect.Request[historyv1.ListRequest]) (*connect.Response[historyv1.ListResponse], error) {
	return connect.NewResponse(&historyv1.ListResponse{Page: &historyv1.Page{Items: f.items, Total: int64(len(f.items))}}), nil
}

// v1 观看历史: 整页的作品信息都没取到 → 报错; 部分没取到、作品已删都与以前一样 (不加字段)。
func Test历史_v1整页没取到时报错(t *testing.T) {
	ok := &historyv1.HistoryItem{MediaId: 1, MediaType: "anime", MediaInfo: &historyv1.MediaInfo{Id: 1, Title: "T"}}
	deleted := &historyv1.HistoryItem{MediaId: 2, MediaType: "anime"}
	unfetched := &historyv1.HistoryItem{MediaId: 3, MediaType: "drama", MediaInfoFailed: true}
	for _, c := range []struct {
		name   string
		items  []*historyv1.HistoryItem
		failed bool
	}{
		{"整页没取到", []*historyv1.HistoryItem{unfetched, deleted}, true},
		{"部分没取到", []*historyv1.HistoryItem{unfetched, ok}, false},
		{"整页都已删", []*historyv1.HistoryItem{deleted}, false},
		{"一部都没有", nil, false},
	} {
		r, err := NewHandler(fixedHistory{items: c.items}).QueryHistory(noPerm, api.QueryHistoryRequestObject{})
		if c.failed {
			if connect.CodeOf(err) != connect.CodeUnavailable {
				t.Errorf("%s: 应返回 unavailable, 实际 %+v err=%v", c.name, r, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := len(r.(api.QueryHistory200JSONResponse).List); got != len(c.items) {
			t.Errorf("%s: 条目应都在, 实际 %d", c.name, got)
		}
		if b, _ := json.Marshal(r); strings.Contains(string(b), "issing") || strings.Contains(string(b), "ailed") {
			t.Errorf("%s: v1 不加字段: %s", c.name, b)
		}
	}
}
