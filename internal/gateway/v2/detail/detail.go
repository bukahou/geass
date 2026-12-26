package detail

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"connectrpc.com/connect"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// core 是一次 GetByID 拆出来的、与类型无关的那部分。
type core struct {
	card     api.MediaCard
	desc     string
	tagIDs   []int64
	episodes []api.Episode
	stills   []string
	facets   []api.DetailFacet
	// releaseDate 发售 / 首播日期 'YYYY-MM-DD' (JST); nil = 未知。
	releaseDate *string
	// totalDuration 专辑各首时长相加 (秒); nil = 不是专辑, 或有一首的时长未知。
	totalDuration *int
	// resolution 源片画质 (目前只有 uraanime 实测); 空串 = 未知。
	resolution string
	// profile 资料 / 别名 / 宣传语 / 演职员 (见 profile.go)。
	profile profile
	// volumes 同系列的各卷 (只有 uraanime / threed / voice, 且系列有两卷以上), 见 seriesVolumes。
	volumes []api.MediaCard
}

// GetMediaDetail GET /api/v2/detail/{mediaType}/{id}。
//
// ⭐ 一个端点吃所有类型, 与 /browse/by-facet 同一个判据: mediaType 决定的是
// "查哪张表", 每个值对应【一条固定的】下游 GetByID —— 静态路由表, 表里没有 if。
//
// ⚠️ 聚合三次下游 (作品 / 进度 / 收藏态)。后两次失败不影响第一次:
// myState 整个省略, 详情照常返回 —— 看不到进度不该让作品打不开。
func (h *Handler) GetMediaDetail(ctx context.Context, req api.GetMediaDetailRequestObject) (api.GetMediaDetailResponseObject, error) {
	// ⛔⛔ 门禁必须在【取数之前】。放到后面的话, 一次下游报错的路径上就可能
	// 把成人内容漏出去, 而那种改动看起来完全无害。
	if err := shared.RequireAdult(ctx, req.MediaType); err != nil {
		return nil, err
	}

	var (
		wg      sync.WaitGroup
		c       core
		cErr    error
		state   *api.MyMediaState
		watched watchProgress
	)
	wg.Add(2)
	go func() { defer wg.Done(); c, cErr = h.fetchCore(ctx, req.MediaType, req.Id) }()
	go func() { defer wg.Done(); state, watched = h.myState(ctx, req.MediaType, req.Id) }()
	wg.Wait()

	if cErr != nil {
		return nil, cErr
	}
	attachEpisodeProgress(c.episodes, watched.byEpisode)
	setResume(state, watched.resume, c.episodes)
	if c.card.VoiceType != nil {
		relabelRatingNotes(state, shared.WorkMeasureWord(req.MediaType, *c.card.VoiceType))
	}
	if volumeProgressTypes[req.MediaType] {
		h.attachVolumeProgress(ctx, req.MediaType, c.volumes)
	}

	// 标签名单独取 —— 取不到就只给 id, ⛔ 不让详情整个失败:
	// 少几个可点的标签, 比作品打不开轻得多。
	tags := h.tagRefs(ctx, c.tagIDs)
	// tag 也是可跳转维度, 追加进 facets, 让客户端一视同仁地渲染成 chip。
	if len(tags) > 0 {
		c.facets = append(c.facets, tagFacet(tags))
	}
	// ⭐ DetailFacet 是「点了去 by-facet」的 chip: by-facet 不支持的组合 (如动画的导演) 不发,
	// 否则客户端画出一个点了就 400 的 chip。判据只有 shared.FacetSupported 那一张表。
	c.facets = supportedFacets(req.MediaType, c.facets)

	out := api.MediaDetail{
		Card:     c.card,
		Tags:     tags,
		Facets:   c.facets,
		Episodes: c.episodes,
		MyState:  state,
	}
	if c.desc != "" {
		out.Description = &c.desc
	}
	if len(c.stills) > 0 {
		out.Stills = &c.stills
	}
	if shared.ReleaseDateReliable(req.MediaType) {
		out.ReleaseDate = c.releaseDate
	}
	out.TotalDurationSeconds = c.totalDuration
	if c.resolution != "" {
		out.SourceResolution = &c.resolution
	}
	setProfile(&out, c.profile)
	if len(c.volumes) > 0 {
		out.Volumes = &c.volumes
		// 「同一系列 · N 集」的量词按这一集的库 (音声「集」、喊麦「首」); 只有音声给 (里番 / 3D 的各卷不给)。
		if c.card.VoiceType != nil {
			w := shared.WorkMeasureWord(req.MediaType, *c.card.VoiceType)
			out.VolumesMeasureWord = &w
		}
	}
	return api.GetMediaDetail200JSONResponse(out), nil
}

// setProfile 把资料块填进响应; 每一项没有值就省略 (契约: ⛔ 不发空数组 / 空串)。
func setProfile(out *api.MediaDetail, p profile) {
	if len(p.altTitles) > 0 {
		out.AltTitles = &p.altTitles
	}
	if p.tagline != "" {
		out.Tagline = &p.tagline
	}
	if len(p.info) > 0 {
		out.Info = &p.info
	}
	if len(p.credits) > 0 {
		out.Credits = &p.credits
	}
}

// fetchCore 是那张静态路由表。
func (h *Handler) fetchCore(ctx context.Context, mt api.MediaType, id int64) (core, error) {
	m := h.media
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.GetByID(ctx, client.NewMediaRequest(ctx, &animev1.GetByIDRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		d := r.Msg.GetDetail()
		a := d.GetAnime()
		card := shared.CardFromAnime(a)
		return core{
			card: card, releaseDate: shared.DateOf(a.GetReleaseDate()), desc: a.GetDescription(), tagIDs: d.GetTagIds(),
			profile:  animeProfile(a, card.Title),
			episodes: episodesFromViews(d.GetEpisodes()),
			facets: facets(
				facet(api.FacetFieldStudio, a.GetStudio()),
				facet(api.FacetFieldDirector, a.GetDirector()),
			),
		}, nil

	case api.MediaTypeDrama:
		r, err := m.Drama.GetByID(ctx, client.NewMediaRequest(ctx, &dramav1.GetByIDRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		d := r.Msg.GetDetail()
		x := d.GetDrama()
		card := shared.CardFromDrama(x)
		return core{
			card: card, releaseDate: shared.DateOf(x.GetReleaseDate()), desc: x.GetDescription(), tagIDs: d.GetTagIds(),
			profile:  dramaProfile(x, card.Title),
			episodes: episodesFromDramaViews(d.GetEpisodes()), stills: d.GetStillUrls(),
			facets: facets(facet(api.FacetFieldCountry, x.GetCountry())),
		}, nil

	case api.MediaTypeMovie:
		r, err := m.Movie.GetByID(ctx, client.NewMediaRequest(ctx, &moviev1.GetByIDRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		d := r.Msg.GetDetail()
		x := d.GetMovie()
		card := shared.CardFromMovie(x)
		return core{
			card: card, releaseDate: shared.DateOf(x.GetReleaseDate()), desc: x.GetDescription(), tagIDs: d.GetTagIds(),
			profile:  movieProfile(x, card.Title),
			episodes: episodesFromMovie(d.GetEpisodes()),
			facets: facets(
				// ⭐⭐ movie 的这三列【都是逗号分隔的多值】, 必须走 multiFacet。
				//
				// 2026-09-12 实测: director 12/56 行含逗号, country 9/56
				// ("HK,CN" / "GB,US,DE" / "贾里德·布什,拜恩·霍华德")。
				// 过去 director / country 走的是 facet(), 把整串原样发出去,
				// 而下游按 FIND_IN_SET 逐个 token 匹配 ⇒ 拿 "US,CA" 去查
				// 【一个也匹配不上】, 返回 200 + 空列表, ⛔ 零报错。
				// 用户看到的是"这个导演只有这一部", 而真相是查询压根没命中。
				//
				// ⚠️ actors 当初用对了 (related.go 的 firstOf 注释早就记了
				// "movie.actors 是 56/56 全多值"), 但同一批列里的另外两个没跟上
				// —— 同一个仓里对同一件事做过一次正确判断, 第二处没沿用。
				multiFacet(api.FacetFieldActor, x.GetActors()),
				multiFacet(api.FacetFieldDirector, x.GetDirector()),
				multiFacet(api.FacetFieldCountry, x.GetCountry()),
			),
		}, nil

	case api.MediaTypeAv:
		r, err := m.Av.GetByID(ctx, client.NewMediaRequest(ctx, &avv1.GetByIDRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		d := r.Msg.GetDetail()
		x := d.GetAv()
		return core{
			// ⚠️ av 无简介字段 (DB 里就没有) —— ⛔ 不要拿 title_en 之类顶替。
			card: shared.CardFromAV(x), releaseDate: shared.DateOf(x.GetReleaseDate()), tagIDs: d.GetTagIds(),
			profile: avProfile(x),
			// ⚠️ av 是单集: 下游给的是【一个 url】而不是列表。这里包成一条 num=1,
			// 客户端因此永远只处理"一个列表"。
			episodes: singleEpisode(d.GetUrl()), stills: d.GetStillUrls(),
			facets: facets(
				multiFacet(api.FacetFieldActress, x.GetActress()),
				facet(api.FacetFieldMaker, x.GetMaker()),
				// 品牌单值 (库里没有含逗号的), by-facet 按整串精确匹配, 原样带过去。
				facet(api.FacetFieldLabel, x.GetLabel()),
				facet(api.FacetFieldSeries, x.GetSeries()),
			),
		}, nil

	case api.MediaTypeUraanime:
		r, err := m.UraAnime.GetByID(ctx, client.NewMediaRequest(ctx, &uraanimev1.GetByIDRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		d := r.Msg.GetDetail()
		x := d.GetUraAnime()
		return core{
			card: shared.CardFromUraAnime(x), releaseDate: shared.DateOf(x.GetReleaseDate()), desc: x.GetDescription(), tagIDs: d.GetTagIds(),
			profile: uraAnimeProfile(x), volumes: h.seriesVolumes(ctx, mt, x.GetSeries(), ""),
			episodes: singleEpisode(d.GetUrl()), stills: d.GetStillUrls(), resolution: x.GetResolution(),
			facets: facets(
				facet(api.FacetFieldSeries, x.GetSeries()),
				// ⭐ 维度是 maker 不是 studio: 这一列装的是发行商 (FANZA メーカー)。
				facet(api.FacetFieldMaker, x.GetMaker()),
				facet(api.FacetFieldLabel, x.GetLabel()),
			),
		}, nil

	case api.MediaTypeThreed:
		r, err := m.Threed.GetByID(ctx, client.NewMediaRequest(ctx, &threedv1.GetByIDRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		d := r.Msg.GetDetail()
		x := d.GetThreed()
		return core{
			card: shared.CardFromThreed(x), releaseDate: shared.DateOf(x.GetReleaseDate()), desc: x.GetDescription(), tagIDs: d.GetTagIds(),
			profile: threedProfile(x), volumes: h.seriesVolumes(ctx, mt, x.GetSeries(), ""),
			episodes: episodesFromThreed(d.GetEpisodes()), stills: d.GetStillUrls(),
			// 下游 ListByStudio / ListBySeries 是精确匹配。维度的中文名见 shared.FacetLabel。
			facets: facets(
				facet(api.FacetFieldStudio, x.GetStudio()),
				facet(api.FacetFieldSeries, x.GetSeries()),
			),
		}, nil

	case api.MediaTypeClip:
		r, err := m.Clip.GetByID(ctx, client.NewMediaRequest(ctx, &clipv1.GetByIDRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		d := r.Msg.GetDetail()
		x := d.GetClip()
		return core{
			card: shared.CardFromClip(x), releaseDate: shared.DateOf(x.GetReleaseDate()), desc: x.GetDescription(), tagIDs: d.GetTagIds(),
			profile:  clipProfile(x),
			episodes: episodesFromClip(d.GetEpisodes()),
			// ⛔ 没有出演 chip: 理由见 clipProfile。题材 chip 照常 (GetMediaDetail 里追加)。
			facets: []api.DetailFacet{},
		}, nil

	case api.MediaTypeAlbum:
		// ⭐ 2026-09-16 起读【新表】music_album (数据侧以 MusicBrainz 为蓝本重建)。
		r, err := m.Music.GetAlbum(ctx, client.NewMediaRequest(ctx, &musicv1.GetAlbumRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		x := r.Msg.GetAlbum()
		return core{
			card: shared.CardFromMusicAlbum(x), desc: x.GetDescription(),
			// ⚠️ 发行日【按精度截断】: 只知到年/月的行在库里补了 01-01 / 01,
			// 原样发出去客户端会把《墨尔本，晴》印成「2006 年 1 月 1 日」——
			// 那不是不精确, 是说了一件假的事 (用户 2026-09-16 裁定)。
			releaseDate: shared.DateByPrecision(x.GetReleaseDate(), x.GetDatePrecision()),
			// ⭐ 专辑的"分集"就是曲目 —— 同一个 Episode 形状, 多带时长与歌词。
			// ⛔ 不为音乐另开一种结构: 客户端的播放列表逻辑因此只有一套。
			episodes:      episodesFromSongs(r.Msg.GetSongs()),
			totalDuration: totalDurationOf(r.Msg),
			facets: facets(
				// ⭐ 跳转用【主歌手本名】, ⛔ 不是 artist_display —— 后者是「许嵩 & 黄龄」,
				// 拿它去 by-facet 一张都查不到, 而那是 200 + 空列表的静默失败。
				facet(api.FacetFieldArtist, x.GetPrimaryArtistName()),
				facet(api.FacetFieldCategory, x.GetCategory()),
			),
		}, nil

	case api.MediaTypeVoice:
		r, err := m.Voice.GetByID(ctx, client.NewMediaRequest(ctx, &voicev1.GetByIDRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		d := r.Msg.GetDetail()
		x := d.GetVoice()
		return core{
			card: shared.CardFromVoice(x), desc: x.GetDescription(), tagIDs: d.GetTagIds(),
			volumes:  h.seriesVolumes(ctx, mt, x.GetSeries(), x.GetStudio()),
			episodes: singleEpisode(d.GetUrl()),
			// ⛔ 无 author facet: 多人拼接串, 点进去匹配不到任何东西。
			// ⚠️ series 用 facet() 单值: 下游精确匹配整串。
			facets: facets(facet(api.FacetFieldSeries, x.GetSeries())),
		}, nil

	case api.MediaTypeSong:
		r, err := m.Music.GetSong(ctx, client.NewMediaRequest(ctx, &musicv1.GetSongRequest{Id: id}))
		if err != nil {
			return core{}, err
		}
		x := r.Msg.GetSong()
		// ⭐ 歌曲的"分集"就是它自己一条 —— 客户端的播放器因此不必为音乐分叉。
		return core{
			card: shared.CardFromMusicSong(x), episodes: songEpisode(x),
			// ⛔ 无简介 (用户裁定歌曲不设), 无分类 (分类挂在专辑上)。
			facets: facets(facet(api.FacetFieldArtist, x.GetPrimaryArtistName())),
		}, nil
	}
	return core{}, connect.NewError(connect.CodeInvalidArgument,
		errors.New("不支持的 mediaType: "+string(mt)))
}

// tagRefs 把 tagIDs 换成 {id,name}。
//
// ⚠️ 取不到名字时【仍然返回带 id 的项】而不是空列表: 客户端点它照样能跳筛选,
// 只是 chip 上没有文字。⛔ 直接丢掉会让"这部作品有几个标签"这件事在 UI 上消失。
func (h *Handler) tagRefs(ctx context.Context, ids []int64) []api.TagRef {
	if len(ids) == 0 {
		return []api.TagRef{}
	}
	out := make([]api.TagRef, 0, len(ids))
	resp, err := h.media.Tag.ListByIDs(ctx, client.NewMediaRequest(ctx, &tagv1.ListByIDsRequest{Ids: ids}))
	if err != nil {
		shared.LogDegraded(ctx, "detail.tagNames", err, "count", len(ids))
		for _, id := range ids {
			out = append(out, api.TagRef{Id: id})
		}
		return out
	}
	named := map[int64]string{}
	for _, t := range resp.Msg.GetItems() {
		named[t.GetId()] = t.GetName()
	}
	for _, id := range ids {
		out = append(out, api.TagRef{Id: id, Name: named[id]})
	}
	return out
}

// ===== facet 构造 =====

// facet 单值属性。空值返回 nil (由 facets 过滤掉) —— ⛔ 不发一个 value 为空的 chip。
//
// ⚠️⚠️ 用它之前先确认那一列【真的是单值】。⛔ 不能凭字段名猜:
// movie 的 director / country 看起来像单值, 实测是逗号分隔的多值,
// 用了 facet() 的后果是 by-facet 返回【200 + 空列表且零报错】(见 movie 分支注释)。
//
// ⭐ 判据是查库, ⛔ 不是读代码: SELECT SUM(col LIKE '%,%') FROM <表>。
// 2026-09-12 逐列实测过一遍, 当时的结论:
//
//	多值 → 必须 multiFacet   movie.director 12/56 · movie.country 9/56 · movie.actors 56/56
//	单值 → facet() 正确       anime.studio · anime.director · drama.country · av.maker
//	                         threed.studio · albums.artist · albums.category
//
// ⚠️ ura_anime.series 有 1 行含逗号, 但它【不是多值】—— 那是系列名本身带逗号
// ("ばくあね, 弟しぼっちゃうぞ", 注意逗号后有空格, 而真多值是 "HK,CN" 无空格),
// 且它下游走 LIKE '%…%' 子串匹配, 整串传下去本来就对。
// ⛔ 谁把它改成 multiFacet 会把系列名截断成"ばくあね"。
// ⇒ ⭐ 扫描只负责【提名】, 判定要看每一条: 含逗号 ≠ 多值。
//
// ⭐ 不收中文名: 名字在出口按 shared.FacetLabel 统一填 (supportedFacets), ⛔ 不在这里写。
func facet(f api.FacetField, v string) *api.DetailFacet {
	if v == "" {
		return nil
	}
	return &api.DetailFacet{Field: f, Value: v}
}

// multiFacet 多值属性 (逗号分隔的主演 / 女优)。
// value 取第一个用于展示, values 带全部 —— 客户端可以渲染成多个 chip。
func multiFacet(f api.FacetField, raw string) *api.DetailFacet {
	vals := splitAll(raw)
	if len(vals) == 0 {
		return nil
	}
	return &api.DetailFacet{Field: f, Value: vals[0], Values: &vals}
}

func tagFacet(tags []api.TagRef) api.DetailFacet {
	vals := make([]string, 0, len(tags))
	name := ""
	for _, t := range tags {
		vals = append(vals, strconv.FormatInt(t.Id, 10))
		if name == "" {
			name = t.Name
		}
	}
	return api.DetailFacet{Field: api.FacetFieldTag, Value: name, Values: &vals}
}

// supportedFacets 只留 by-facet 支持的 (mt, field) —— 见 GetMediaDetail 里的说明;
// 并按 shared.FacetLabel 填中文名 (与 filter-options 同一张表, 同一 (类型, 维度) 只有一个叫法)。
func supportedFacets(mt api.MediaType, fs []api.DetailFacet) []api.DetailFacet {
	out := make([]api.DetailFacet, 0, len(fs))
	for _, f := range fs {
		if shared.FacetSupported(mt, f.Field) {
			f.Label = shared.FacetLabel(mt, f.Field)
			out = append(out, f)
		}
	}
	return out
}

func facets(items ...*api.DetailFacet) []api.DetailFacet {
	out := make([]api.DetailFacet, 0, len(items))
	for _, it := range items {
		if it != nil {
			out = append(out, *it)
		}
	}
	return out
}

// splitAll 拆逗号多值串, 去空白与空项。
func splitAll(raw string) []string {
	if raw == "" {
		return nil
	}
	out := []string{}
	start := 0
	for i := 0; i <= len(raw); i++ {
		if i == len(raw) || raw[i] == ',' {
			s := trimSpace(raw[start:i])
			if s != "" {
				out = append(out, s)
			}
			start = i + 1
		}
	}
	return out
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

// volumesMax 「这一系列」最多列几卷 (实测最长的系列: 里番 9 卷, 音声 12 集)。
// ⚠️ 不超过 history.ListProgressByMedia 一次能查的个数 (100): 各卷的观看状态一次取齐。
const volumesMax = 50

// volumeProgressTypes 「这一系列」各卷的卡带我的观看状态 (MediaCard.myProgress) 的类型 ——
// 作品页按卷选集的类型 (里番一卷一部, 作品页的「选卷」要标出看过哪几卷)。
//
//mediatype:overrides -- 没写的类型, 各卷的卡不带观看状态
var volumeProgressTypes = map[api.MediaType]bool{api.MediaTypeUraanime: true}

// attachVolumeProgress 把我看各卷的观看状态挂到 volumes 的卡上: 一次批量调用 history.ListProgressByMedia,
// 只挂有记录的卷 (⛔ 不补「进度 0」)。访客不查; 取不到时都不挂 (记降级日志), ⛔ 不让作品页失败 ——
// 与 myState 的降级同一条规矩。
func (h *Handler) attachVolumeProgress(ctx context.Context, mt api.MediaType, vols []api.MediaCard) {
	if len(vols) == 0 || h.history == nil || client.ForwardedUserID(ctx) == "" {
		return
	}
	ids := make([]int64, 0, len(vols))
	for _, v := range vols {
		ids = append(ids, v.MediaId)
	}
	r, err := h.history.ListProgressByMedia(ctx, client.NewMediaRequest(ctx, &historyv1.ListProgressByMediaRequest{
		MediaType: shared.DownstreamMediaType(mt), MediaIds: ids}))
	if err != nil {
		shared.LogDegraded(ctx, "detail.volumes.progress", err, "media_type", string(mt), "count", len(ids))
		return
	}
	byID := make(map[int64]*historyv1.EpisodeProgress, len(r.Msg.GetItems()))
	for _, it := range r.Msg.GetItems() {
		byID[it.GetMediaId()] = it.GetProgress()
	}
	for i := range vols {
		if p := byID[vols[i].MediaId]; p != nil {
			vols[i].MyProgress = shared.EpisodeProgressOf(p)
		}
	}
}

// seriesVolumes 同系列的全部各卷 (卷号正序, 含本卷) —— 与 by-facet 的 series 维度同一个下游、同一个顺序。
//
// 不到两卷 (只有本卷) 时不给: 一卷的「系列」没有可列的东西, 相关作品那边也不会出同系列一组。
// ⚠️ 取不到时省略 (记降级日志), ⛔ 不让作品页失败 —— 与 myState 的降级同一条规矩。
// voiceStudio 只对 voice 有意义: 音声的系列 = (出品方, 系列名), 空串 = 没有出品方 (照样作为条件带下去);
// 这一点与 by-facet 不同 (那边只按名字)。
func (h *Handler) seriesVolumes(ctx context.Context, mt api.MediaType, series, voiceStudio string) []api.MediaCard {
	if series == "" {
		return nil
	}
	var (
		cards []api.MediaCard
		err   error
	)
	m := h.media
	//mediatype:except anime drama movie album song av clip -- 作品页不列「这一系列」
	switch mt {
	case api.MediaTypeUraanime:
		var r *connect.Response[uraanimev1.ListBySeriesResponse]
		if r, err = m.UraAnime.ListBySeries(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListBySeriesRequest{Series: series, Page: 1, PageSize: volumesMax})); err == nil {
			cards = shared.CardsFromUraAnime(r.Msg.GetPage().GetItems())
		}
	case api.MediaTypeThreed:
		var r *connect.Response[threedv1.ListBySeriesResponse]
		if r, err = m.Threed.ListBySeries(ctx, client.NewMediaRequest(ctx, &threedv1.ListBySeriesRequest{Series: series, Page: 1, PageSize: volumesMax})); err == nil {
			cards = shared.CardsFromThreed(r.Msg.GetPage().GetItems())
		}
	case api.MediaTypeVoice:
		// 集号正序、没有集号的排最后 —— 下游排好 (voice.episodeOrder), 客户端照这个顺序列与成播放队列
		var r *connect.Response[voicev1.ListBySeriesResponse]
		if r, err = m.Voice.ListBySeries(ctx, client.NewMediaRequest(ctx, &voicev1.ListBySeriesRequest{
			Series: series, Studio: &voiceStudio, Page: 1, PageSize: volumesMax})); err == nil {
			cards = shared.CardsFromVoice(r.Msg.GetPage().GetItems())
		}
	default:
		return nil
	}
	if err != nil {
		shared.LogDegraded(ctx, "detail.volumes", err, "media_type", string(mt))
		return nil
	}
	if len(cards) < 2 {
		return nil
	}
	return cards
}
