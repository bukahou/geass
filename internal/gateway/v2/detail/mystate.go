package detail

import (
	"context"
	"errors"
	"slices"
	"sync"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// myState 并发取"我与这部作品的关系": 进度 + 收藏态 + 追番态 + 评分。
//
// ⭐ 访客 (免登录浏览) 没有"我": 只带「能不能追 / 收藏 / 打分 / 加入片单」四项 (与人无关, 由 library / favorite 回答),
// 作品页据此照常显示这些按钮, 访客点了去登录。⛔ 不查进度, 也不带 isFollowing / isFavorited / myRating。
//
// ⚠️ 每次调用【都可能失败】, 失败的那一块省略、全都取不到时整个 myState 省略, 而不是给默认值 ——
// ⛔ 发一个"进度 0 / 未收藏"会把"查不到"显示成"没看过", 对用户是两件不同的事,
// 而且续播位置错了会直接从头开始放。
//
// ⚠️ 详情本身【不等】这两个调用的成功与否: 看不到自己看到第几分钟,
// 不该让作品打不开。
//
// 第二个返回值要等选集取回来才能挂到响应上 (见 watchProgress);
// 与作品级进度出自同一次 history 调用 (include_episodes), 不另打一次。
func (h *Handler) myState(ctx context.Context, mt api.MediaType, id int64) (*api.MyMediaState, watchProgress) {
	down := shared.DownstreamMediaType(mt)
	if down == "" {
		return nil, watchProgress{}
	}
	visitor := client.ForwardedUserID(ctx) == ""

	var (
		wg       sync.WaitGroup
		item     *historyv1.HistoryItem
		episodes []*historyv1.EpisodeProgress
		resume   *historyv1.ResumePoint
		// progressDown: 进度调用【真的失败】才置真。
		// 「没看过」(item 缺失) 与「此类型没有进度」(trackable=false) 是 history 的成功结果, 不算;
		// NotFound 也不算 —— 那是旧版 history 表达「没看过」的方式 (滚动发布期间仍可能遇到)。
		progressDown bool
		fav          *bool
		canFav       *bool
		follow       *bool
		canFol       *bool
		canCollect   *bool
		canRate      *bool
		myRating     *int
		ratingLevels *[]api.RatingLevel
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		if h.history == nil || visitor {
			return
		}
		r, err := h.history.GetProgress(ctx, client.NewMediaRequest(ctx,
			&historyv1.GetProgressRequest{MediaType: down, MediaId: id, IncludeEpisodes: true}))
		if err != nil {
			shared.LogDegraded(ctx, "detail.myState.progress", err, "media_type", string(mt), "media_id", id)
			progressDown = connect.CodeOf(err) != connect.CodeNotFound
			return
		}
		item = r.Msg.GetItem()
		episodes = r.Msg.GetEpisodes()
		resume = r.Msg.GetResume()
	}()
	// ⭐ 收藏态 + 能不能收藏 —— 与下面的追番同一个模式: 「哪些类型可收藏」只问 favorite,
	//   ⛔ 网关不另抄类型清单。(以前没有这个字段, 音声页显示了一个点了必报 400 的「收藏」)
	go func() {
		defer wg.Done()
		if h.favorite == nil {
			return
		}
		r, err := h.favorite.Check(ctx, client.NewMediaRequest(ctx,
			&favoritev1.CheckRequest{MediaType: down, MediaId: id}))
		if err != nil {
			shared.LogDegraded(ctx, "detail.myState.favorite", err, "media_type", string(mt), "media_id", id)
			return
		}
		c := r.Msg.GetFavoritable()
		canFav = &c
		if c && !visitor {
			v := r.Msg.GetStatus().GetIsFavorited()
			fav = &v
		}
	}()
	// ⭐ 追番态 + 能不能追, 以及能不能加入片单 —— 作品页的「在追」「加入片单」按钮要靠它们渲染。
	//
	// ⭐ 「哪些类型可追」只问 library (它的业务规则), ⛔ 网关不另抄一份类型清单:
	//   以前这里有一份, 前端又按自己的理解显示按钮, 结果电影 / AV 上出现了一个点了必报错的「在追」。
	go func() {
		defer wg.Done()
		if h.lib == nil {
			return
		}
		r, err := h.lib.CheckFollows(ctx, client.NewMediaRequest(ctx,
			&libraryv1.CheckFollowsRequest{MediaType: down, MediaIds: []int64{id}}))
		if err != nil {
			shared.LogDegraded(ctx, "detail.myState.follow", err, "media_type", string(mt), "media_id", id)
			return
		}
		// 片单收不收这一类由 library 说; 片单只展示公开作品 (与片单列表同一个判断), 私密作品加进去也看不到
		collect := r.Msg.GetCollectable() && slices.Contains(shared.CollectionTypes(), down)
		canCollect = &collect
		c := r.Msg.GetFollowable()
		canFol = &c
		if c && !visitor {
			v := len(r.Msg.GetFollowedIds()) > 0
			follow = &v
		}
	}()
	// ⭐ 能不能打分 + 我的评分 —— 同一个模式: 「哪些类型可打分」只问 favorite (CheckRatings.rateable),
	//   ⛔ 网关不另抄类型清单。访客由 favorite 只回答 rateable。
	go func() {
		defer wg.Done()
		if h.favorite == nil {
			return
		}
		r, err := h.favorite.CheckRatings(ctx, client.NewMediaRequest(ctx,
			&favoritev1.CheckRatingsRequest{MediaType: down, MediaIds: []int64{id}}))
		if err != nil {
			shared.LogDegraded(ctx, "detail.myState.rating", err, "media_type", string(mt), "media_id", id)
			return
		}
		c := r.Msg.GetRateable()
		canRate = &c
		if !c {
			return
		}
		// 量词先按类型给 (音声「集」); 分库的量词要等作品资料, 由 relabelRatingNotes 补。
		if lv := ratingLevelsOf(r.Msg.GetLevels(), shared.WorkMeasureWord(mt, "")); lv != nil {
			ratingLevels = lv
		} else {
			// 能打分却没给档位 (下游版本不一致): 省略星级说明, ⛔ 不在这里补一份门槛。
			shared.LogDegraded(ctx, "detail.myState.ratingLevels", errNoRatingLevels, "media_type", string(mt), "media_id", id)
		}
		if visitor {
			return
		}
		for _, x := range r.Msg.GetRatings() {
			if x.GetMediaId() == id {
				v := int(x.GetStars())
				myRating = &v
			}
		}
	}()
	wg.Wait()

	watched := watchProgress{resume: resume}
	if len(episodes) > 0 {
		watched.byEpisode = make(map[int32]*historyv1.EpisodeProgress, len(episodes))
		for _, e := range episodes {
			watched.byEpisode[e.GetEpisode()] = e
		}
	}

	if item == nil && resume == nil && canFav == nil && canFol == nil && canRate == nil && !progressDown {
		// 各块都没拿到、也没有要告诉客户端的故障 → 整个省略。
		return nil, watched
	}
	s := &api.MyMediaState{}
	// ⭐ 进度取不到要明说: 客户端据此暂停上报, ⛔ 否则从头播放的位置会覆盖库里的真实进度
	if progressDown {
		v := true
		s.ProgressUnavailable = &v
	}
	if canFav != nil {
		s.CanFavorite = canFav
	}
	if fav != nil {
		s.IsFavorited = fav
	}
	if canFol != nil {
		s.CanFollow = canFol
	}
	if follow != nil {
		s.IsFollowing = follow
	}
	if canCollect != nil {
		s.CanCollect = canCollect
	}
	if canRate != nil {
		s.CanRate = canRate
	}
	if myRating != nil {
		s.MyRating = myRating
	}
	if ratingLevels != nil {
		s.RatingLevels = ratingLevels
	}
	if item != nil {
		p := item.GetProgressPercent()
		c := item.GetIsCompleted()
		s.ProgressPercent = &p
		s.IsCompleted = &c
		if ep := item.GetEpisode(); ep > 0 {
			v := int(ep)
			s.Episode = &v
		}
		if w := item.GetWatchDuration(); w > 0 {
			v := int(w)
			s.WatchedSeconds = &v
		}
		// 剩余秒数由 history 算; 时长未知时下游不设, 这里照样省略
		if item.RemainingSeconds != nil {
			v := int(item.GetRemainingSeconds())
			s.RemainingSeconds = &v
		}
	}
	return s, watched
}

// watchProgress 要对着选集才能挂上响应的那部分进度。
type watchProgress struct {
	// byEpisode 有记录的各集 (按集号), 由 attachEpisodeProgress 挂到 episodes[] 上
	byEpisode map[int32]*historyv1.EpisodeProgress
	// resume 点「播放」时从哪开始 (history 判的), 由 setResume 对到选集上; 不知道时为 nil
	resume *historyv1.ResumePoint
}

// ratingNotRecommendedNote 打了「不再推荐」那几档时的说明, 量词随作品 (音声「这一集」、喊麦「这一首」)。
// 哪几档由 favorite 定 (RatingLevel.not_recommended), 这里只给叫法; 量词只从 shared.WorkMeasureWord 取。
func ratingNotRecommendedNote(measureWord string) string {
	return "以后不再推荐这一" + measureWord
}

var errNoRatingLevels = errors.New("favorite 说能打分却没给评分档位")

// ratingLevelsOf favorite 的评分档位 → 契约 (原样翻译, 挂上中文叫法, 量词 measureWord); 没给档位时 nil。
func ratingLevelsOf(levels []*favoritev1.RatingLevel, measureWord string) *[]api.RatingLevel {
	if len(levels) == 0 {
		return nil
	}
	out := make([]api.RatingLevel, 0, len(levels))
	for _, l := range levels {
		notRecommended := l.GetNotRecommended()
		lv := api.RatingLevel{Stars: int(l.GetStars()), NotRecommended: &notRecommended}
		if notRecommended {
			note := ratingNotRecommendedNote(measureWord)
			lv.Note = &note
		}
		out = append(out, lv)
	}
	return &out
}

// relabelRatingNotes 按作品所在的库重写说明里的量词 (喊麦「这一首」)。
// myState 与作品资料并发取, 取 myState 时还不知道是哪个库, 所以在两者都回来后补这一步。
// 只改已带说明的档 (= favorite 说不再推荐的那几档), ⛔ 不在这里判断哪几档该带。
func relabelRatingNotes(s *api.MyMediaState, measureWord string) {
	if s == nil || s.RatingLevels == nil {
		return
	}
	for i := range *s.RatingLevels {
		if (*s.RatingLevels)[i].Note != nil {
			note := ratingNotRecommendedNote(measureWord)
			(*s.RatingLevels)[i].Note = &note
		}
	}
}

// attachEpisodeProgress 把各集的进度挂到对应的那一集上 (按集号对上); 没有记录的集不挂。
// 只做形状映射: 是否看完、剩余秒数都是 history 算好的, ⛔ 这里不重算。
func attachEpisodeProgress(eps []api.Episode, byEpisode map[int32]*historyv1.EpisodeProgress) {
	if len(byEpisode) == 0 {
		return
	}
	for i := range eps {
		if p := byEpisode[int32(eps[i].Num)]; p != nil {
			eps[i].MyProgress = shared.EpisodeProgressOf(p)
		}
	}
}
