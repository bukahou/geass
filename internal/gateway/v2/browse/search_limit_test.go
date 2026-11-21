package browse

import (
	"context"
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// limit 超出契约上限 (20) 时按上限取, 不 panic、不把超大值截成 0 或负数传下去。
// 阳性对照: 合法的 limit 原样传下去。
func Test搜索_limit超大按上限取(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background())
	for _, tc := range []struct {
		limit int
		want  int32
	}{{4294967296, 20}, {1 << 40, 20}, {1000, 20}, {7, 7}} {
		anime := &fakeAnimeSearch{total: 100}
		h := searchHandler(anime, &fakeAVSearch{})
		if _, err := search(t, h, ctx, api.SearchAllParams{Q: "x", Types: ptrOf("anime"), Limit: ptrOf(tc.limit)}); err != nil {
			t.Fatalf("limit=%d: %v", tc.limit, err)
		}
		if len(anime.calls) != 1 || anime.calls[0].PageSize != tc.want || anime.calls[0].Page != 1 {
			t.Errorf("limit=%d: 下游应收到 page=1 page_size=%d, 实际 %+v", tc.limit, tc.want, anime.calls)
		}
	}
}

// 游标里的 offset 是客户端可改的; 大到超出 int32 时当坏游标从头取, 不能算出负的页码。
func Test搜索_游标偏移超大从头开始(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background())
	anime := &fakeAnimeSearch{total: 100}
	h := searchHandler(anime, &fakeAVSearch{})
	cursor := shared.EncodeOffsetCursor(1 << 40)
	if _, err := search(t, h, ctx, api.SearchAllParams{Q: "x", Types: ptrOf("anime"), Cursor: &cursor}); err != nil {
		t.Fatal(err)
	}
	if len(anime.calls) != 1 || anime.calls[0].Page != 1 {
		t.Errorf("超大偏移应从第 1 页取, 实际 %+v", anime.calls)
	}
}
