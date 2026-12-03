package browse

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// spotlightPool 代表作的候选范围: 这一类评分最高的前 12 部 (再从中筛有图的)。
const spotlightPool = 12

// GetSpotlight GET /api/v2/browse/{mediaType}/spotlight —— 分类页头部的底图: 这一类今天的代表作。
//
// 规则: 评分最高的前 spotlightPool 部里有图的 (movie / drama 要有横版剧照, anime 有封面即可),
// 按 JST 日期每天换一部; 同一天所有人同一部。一部合格的都没有 → 404。
//
// ⭐ 「每天换一部」放在网关, 沿用 /browse/today 的先例 (确定性散列, 不是推荐算法)。
// ⚠️ 与 today 不同, 种子【不掺用户 id】: 这是分类页的门面, 不是个人化的位置。
// ⭐ 门禁先于类型判断, 与其它 {mediaType} 端点同一个顺序; 类型由 fetchRated 判 (anime / movie / drama, 其余 400)。
func (h *Handler) GetSpotlight(ctx context.Context, req api.GetSpotlightRequestObject) (api.GetSpotlightResponseObject, error) {
	mt := req.MediaType
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	cards, err := h.fetchRated(ctx, mt, 1, spotlightPool)
	if err != nil {
		return nil, err
	}
	card, ok := pickSpotlight(mt, cards, time.Now())
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("这一类还没有可作代表作的作品"))
	}
	return api.GetSpotlight200JSONResponse(card), nil
}

// pickSpotlight 从候选里筛出有图的, 按 (类型, JST 日期) 的散列挑一部。没有合格的时 ok=false。
//
// ⚠️ 候选的顺序来自下游 (rating DESC, id DESC 的全序), 所以同一天、同一批数据挑出的一定是同一部。
func pickSpotlight(mt api.MediaType, cards []api.MediaCard, at time.Time) (api.MediaCard, bool) {
	pool := make([]api.MediaCard, 0, len(cards))
	for _, c := range cards {
		if hasSpotlightImage(c) {
			pool = append(pool, c)
		}
	}
	if len(pool) == 0 {
		return api.MediaCard{}, false
	}
	return pool[spotlightSeed(mt, at)%uint64(len(pool))], true
}

// hasSpotlightImage 能不能当头图: movie / drama 要有横版剧照 (头图是整屏宽的横图), anime 有封面即可。
func hasSpotlightImage(c api.MediaCard) bool {
	switch c.MediaType {
	case api.MediaTypeMovie, api.MediaTypeDrama:
		return c.BackdropUrl != nil && *c.BackdropUrl != ""
	}
	return c.CoverUrl != ""
}

// spotlightSeed 挑选的种子: 类型 + JST 日期 (与 todaySeed 同一个散列与日期口径, 不含用户 id)。
// 类型进种子, 三个分类页各自轮换, 而不是同一天都落在候选里的同一个位置。
func spotlightSeed(mt api.MediaType, at time.Time) uint64 {
	return hashOf("spotlight|" + string(mt) + "|" + at.In(shared.SiteZone).Format("2006-01-02"))
}
