package browse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// spotlightPool 代表作的候选范围: 这一类评分最高 (私密类型: 最新发布 / 最新入库) 的前 12 部, 再从中筛有图的。
const spotlightPool = 12

// GetSpotlight GET /api/v2/browse/{mediaType}/spotlight —— 分类页头部的底图: 这一类今天的代表作。
//
// 规则: 候选 (spotlightCandidates) 里有图的 (hasSpotlightImage), 按 JST 日期每天换一部;
// 同一天所有人同一部。一部合格的都没有 → 404。
//
// ⭐ 「每天换一部」放在网关, 沿用 /browse/today 的先例 (确定性散列, 不是推荐算法)。
// ⚠️ 与 today 不同, 种子【不掺用户 id】: 这是分类页的门面, 不是个人化的位置。
// ⭐ 门禁先于类型判断, 与其它 {mediaType} 端点同一个顺序; 不支持的类型 (voice / album / song) 由 fetchRated 回 400。
func (h *Handler) GetSpotlight(ctx context.Context, req api.GetSpotlightRequestObject) (api.GetSpotlightResponseObject, error) {
	mt := req.MediaType
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	cards, err := h.spotlightCandidates(ctx, mt)
	if err != nil {
		return nil, err
	}
	card, ok := pickSpotlight(mt, cards, time.Now())
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("这一类还没有可作代表作的作品"))
	}
	return spotlightResponse{MediaCard: card, StillUrls: h.spotlightStills(ctx, card)}, nil
}

// spotlightStillMax 代表作带几张剧照 (私密分类页头部右边那一条: 竖版海报类排 5 张, 横版类封面 + 2 张)。
const spotlightStillMax = 5

// spotlightStills 私密类型 (av / uraanime / threed) 代表作的前几张剧照; 其余类型与取不到时 nil (省略, 记降级日志)。
// ⭐ 剧照只在详情里有, 一次 GetByID (与私密主打位 fillPrivateDetails 同一个取法)。
func (h *Handler) spotlightStills(ctx context.Context, c api.MediaCard) *[]string {
	//mediatype:except anime drama movie album song clip voice -- 代表作不带剧照
	switch c.MediaType {
	case api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed:
	default:
		return nil
	}
	_, stills, err := h.privateDetailOf(ctx, c.MediaType, c.MediaId)
	if err != nil {
		shared.LogDegraded(ctx, "browse.spotlight.stills", err, "media_type", string(c.MediaType), "media_id", c.MediaId)
		return nil
	}
	if len(stills) > spotlightStillMax {
		stills = stills[:spotlightStillMax]
	}
	if len(stills) == 0 {
		return nil
	}
	return &stills
}

// spotlightResponse 代表作的响应: MediaCard 的全部字段 + stillUrls (契约 SpotlightCard = allOf [MediaCard, {stillUrls}])。
//
// ⭐ 不用生成的 api.SpotlightCard: oapi-codegen 把 allOf 展开成一份【另抄的】结构体 (连枚举类型都另起名字),
// 用它就得逐字段从 MediaCard 抄过去, MediaCard 以后加字段这里会静默漏掉。嵌入 MediaCard 后 JSON 字段原样摊平,
// 线上形状与契约一致, 且卡片字段只有 shared.CardFromXxx 一个出处。
type spotlightResponse struct {
	api.MediaCard
	StillUrls *[]string `json:"stillUrls,omitempty"`
}

// VisitGetSpotlightResponse 照生成的 200 JSON 响应的写法输出。
// 先编码进缓冲再写头: 编码失败时不会已经发出 200。
func (r spotlightResponse) VisitGetSpotlightResponse(w http.ResponseWriter) error {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(r); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, err := buf.WriteTo(w)
	return err
}

// spotlightCandidates 代表作的候选 (前 spotlightPool 部, 下游给的是全序, 同一批数据同一个顺序)。
//
//   - av / uraanime / threed: 最新发布 —— 私密内容没有评分, 头图要新; 有剧照的才合格 (见 hasSpotlightImage)。
//   - clip: 最新入库 —— 短剧的发行日不可靠。
//   - 其余: 评分最高 (fetchRated 只认 anime / movie / drama, 其余类型 400)。
func (h *Handler) spotlightCandidates(ctx context.Context, mt api.MediaType) ([]api.MediaCard, error) {
	//mediatype:except anime drama movie album song voice -- 走 fetchRated, 没有评分的由它回 400
	switch mt {
	case api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed:
		return h.fetchList(ctx, mt, orderReleased, noAlbumGroup, 1, spotlightPool)
	case api.MediaTypeClip:
		return h.fetchList(ctx, mt, orderAdded, noAlbumGroup, 1, spotlightPool)
	}
	return h.fetchRated(ctx, mt, 1, spotlightPool)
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

// hasSpotlightImage 能不能当头图: movie / drama 要有横版剧照 (头图是整屏宽的横图),
// av / uraanime / threed 要有剧照 (backdropUrl 是第一张剧照; 封套是背面 + 书脊 + 正面的拼图, 不适合铺满),
// anime / clip 有封面即可。
func hasSpotlightImage(c api.MediaCard) bool {
	//mediatype:except anime album song clip voice -- 有封面就能当头图
	switch c.MediaType {
	case api.MediaTypeMovie, api.MediaTypeDrama, api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed:
		return c.BackdropUrl != nil && *c.BackdropUrl != ""
	}
	return c.CoverUrl != ""
}

// spotlightSeed 挑选的种子: 类型 + JST 日期 (与 todaySeed 同一个散列与日期口径, 不含用户 id)。
// 类型进种子, 三个分类页各自轮换, 而不是同一天都落在候选里的同一个位置。
func spotlightSeed(mt api.MediaType, at time.Time) uint64 {
	return hashOf("spotlight|" + string(mt) + "|" + at.In(shared.SiteZone).Format("2006-01-02"))
}
