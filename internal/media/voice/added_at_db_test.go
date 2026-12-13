package voice

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/internal/media/shared"
)

// ⭐ created_at 存的是 UTC 墙上时间 (入库脚本的会话不设时区, 库的系统时区是 UTC), 连接串 loc=Asia/Tokyo 读出来是 JST 墙上时间。
// 给出去的三处都要按 UTC 解读, 且彼此一致:
//   - 卡片的入库时刻 (ListByIDs → Voice.created_at → 网关 addedAt): 2026-12-08 20:47:12 → 20:47:12Z
//   - 目录的入库时刻 (ListCatalog → CatalogEntry.created_at, library 按它排「最近入库」): 同一时刻
//   - top-facets「最近更新」的日期 (latestDate): JST 日期 —— 20:47:12Z = JST 12-09 05:47 ⇒ 12-09 (按 UTC 取日会是 12-08)
//
// 阳性对照: 14:00:00Z = JST 12-08 23:00 ⇒ 12-08 (不跨日的两种取法相同)。
func TestDB_入库时刻按UTC墙上时间_卡片目录与最近更新一致(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db,
		voiceRow{id: 201, author: "晚上入库", created: "2026-12-08 20:47:12"},
		voiceRow{id: 202, author: "白天入库", created: "2026-12-08 14:00:00"},
	)
	api := NewAPI(NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid")))
	ctx := context.Background()
	late := time.Date(2026, 12, 8, 20, 47, 12, 0, time.UTC)
	early := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)

	byIDs, err := api.ListByIDs(ctx, connect.NewRequest(&voicev1.ListByIDsRequest{Ids: []int64{201, 202}}))
	if err != nil {
		t.Fatal(err)
	}
	cards := map[int64]time.Time{}
	for _, v := range byIDs.Msg.GetItems() {
		cards[v.GetId()] = v.GetCreatedAt().AsTime()
	}
	if !cards[201].Equal(late) || !cards[202].Equal(early) {
		t.Fatalf("卡片的入库时刻应是 %v / %v (UTC 墙上时间), 实际 %v / %v", late, early, cards[201], cards[202])
	}

	cat, err := api.ListCatalog(ctx, connect.NewRequest(&voicev1.ListCatalogRequest{VoiceType: "audio_drama"}))
	if err != nil {
		t.Fatal(err)
	}
	catalog := map[int64]time.Time{}
	for _, e := range cat.Msg.GetItems() {
		catalog[e.GetId()] = e.GetCreatedAt().AsTime()
	}
	if !catalog[201].Equal(late) || !catalog[202].Equal(early) {
		t.Fatalf("目录的入库时刻应与卡片相同 %v / %v, 实际 %v / %v", late, early, catalog[201], catalog[202])
	}

	stats, err := api.ListFacetStats(ctx, connect.NewRequest(&voicev1.ListFacetStatsRequest{Dim: facetv1.Dim_DIM_AUTHOR, Order: facetv1.FacetOrder_FACET_ORDER_LATEST}))
	if err != nil {
		t.Fatal(err)
	}
	jst := time.FixedZone("JST", 9*3600)
	dates := map[string]string{}
	var order []string
	for _, s := range stats.Msg.GetItems() {
		dates[s.GetValue()] = s.GetLatestAt().AsTime().In(jst).Format(time.DateOnly)
		order = append(order, s.GetValue())
	}
	if dates["晚上入库"] != "2026-12-09" || dates["白天入库"] != "2026-12-08" {
		t.Fatalf("最近更新的日期应按 JST 取: 晚上入库 2026-12-09 / 白天入库 2026-12-08, 实际 %v", dates)
	}
	if len(order) != 2 || order[0] != "晚上入库" {
		t.Fatalf("最近更新应 晚上入库 (12-09) 在前, 实际 %v", order)
	}
}
