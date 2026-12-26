// Package shared 是 v2 网关的公共件: MediaCard 映射、分页游标、facet 常量。
//
// # 为什么 MediaCard 的 mapper 只有这一份
//
// 每种媒体各一套 DTO 的话 (Anime / Drama / Movie … 9 套), 客户端要写 9 个
// decoder, 服务端要维护 9 份 mapper —— 而它们 90% 的字段是同一件事。
// 所以把"列表里的一项"收敛成【一个】MediaCard: 共有字段必填, 类型特有的字段可选,
// 没有就省略 (⛔ 不发 null)。
//
// ⭐ 所以本文件是 v2 里【唯一】的 proto → 列表 DTO 转换点。
// 各 feature 包只调 CardFromXxx, ⛔ 不自己拼 MediaCard —— 一旦有第二处,
// "封面 URL 怎么来""评分为 0 算不算有值"这类判断就会开始漂移。
package shared

import (
	"strconv"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/cardmeta"
	"github.com/bukahou/geass/internal/mediatitle"
)

// ===== 可选字段的构造 =====
//
// 契约规定"没有值就省略字段"(omitempty), 所以这几个 helper 在零值时返回 nil。
//
// ⚠️ 判据是【零值】而不是"字段存在": rating=0 表示"没有评分"而不是"评分 0 分" ——
// 站内实测最低分是 3.6, 0 分作品不存在。若将来真的允许 0 分, 这里要改成
// proto 的 optional (有 presence), ⛔ 不要在这里加特例。

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// OptInt 把 0 折成 nil (契约: 没有值就省略字段, ⛔ 不发 null)。各 feature 包也用它。
func OptInt(v int32) *int {
	if v == 0 {
		return nil
	}
	n := int(v)
	return &n
}

func intPtr(v int32) *int { return OptInt(v) }

func ratingPtr(v float64) *float64 {
	if v == 0 {
		return nil
	}
	return &v
}

func boolPtr(v bool) *bool { return &v }

// yearOf 从 protobuf Timestamp 取年份。
//
// ⚠️ 按 Asia/Tokyo 取 —— 站内的 release_date 是日期语义 (没有时刻),
// 而 DB 里存的是 JST 当天的 00:00。若按 UTC 取, 1 月 1 日的作品会变成上一年。
// 这与日记按 JST 切日是同一条理由。
func yearOf(ts *timestamppb.Timestamp) *int {
	if ts == nil || !ts.IsValid() {
		return nil
	}
	y := ts.AsTime().In(SiteZone).Year()
	if y <= 1 {
		return nil
	}
	return &y
}

// DateOf 把 protobuf Timestamp 格式化成 'YYYY-MM-DD' (按 JST)。取不到返回 nil。
//
// ⚠️ 与 yearOf 同一条理由: release_date 是日期语义, DB 存的是 JST 当天 00:00,
// 转成 Timestamp 后是 UTC 前一天 15:00。按 UTC 格式化会整整早一天。
func DateOf(ts *timestamppb.Timestamp) *string {
	if ts == nil || !ts.IsValid() {
		return nil
	}
	t := ts.AsTime().In(SiteZone)
	if t.Year() <= 1 {
		return nil
	}
	v := t.Format("2006-01-02")
	return &v
}

// TimeOf 把 protobuf Timestamp 转成 UTC 时刻 (序列化成以 Z 结尾的 RFC3339)。取不到返回 nil。
//
// ⚠️ 与 DateOf 不同: 这里是真正的时刻 (如入库时刻), 时区换算交给客户端, ⛔ 不按站点时区截成日期。
func TimeOf(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil || !ts.IsValid() {
		return nil
	}
	t := ts.AsTime().UTC()
	if t.Year() <= 1 {
		return nil
	}
	return &t
}

// applyMeta 把副标题字段填进卡片。
//
// 哪个类型给哪几项在 cardmeta —— 浏览卡片 (下面的 CardFromXxx) 与「我的」里的卡
// (CardFromHistoryInfo / CardFromFavoriteInfo) 都经这里, 这里只管零值省略与日期按站点时区取。
func applyMeta(c *api.MediaCard, m cardmeta.Meta) {
	if ReleaseDateReliable(c.MediaType) {
		c.Year = yearOf(m.ReleaseDate)
		c.ReleaseDate = DateOf(m.ReleaseDate)
	}
	c.AddedAt = TimeOf(m.AddedAt)
	c.Rating = ratingPtr(m.Rating)
	c.TotalEpisodes = intPtr(m.TotalEpisodes)
	if m.IsCompleted != nil {
		c.IsCompleted = boolPtr(*m.IsCompleted)
	}
	c.DurationSeconds = intPtr(m.DurationSeconds)
	c.Code = strPtr(m.Code)
	c.WorkTitle = strPtr(m.WorkTitle)
	if len(m.Cast) > 0 {
		cast := append([]string(nil), m.Cast...)
		c.Cast = &cast
		c.CastCount = intPtr(m.CastCount)
	}
	c.Maker = strPtr(m.Maker)
	c.Volume = intPtr(m.Volume)
	c.Series = strPtr(m.Series)
	c.Author = strPtr(m.Author)
	c.EpisodeNo = intPtr(m.EpisodeNo)
	c.SeasonNo = intPtr(m.SeasonNo)
	c.Description = strPtr(m.Description)
	// 取值直接用下游字面量 (契约枚举与库里的取值同一组); 空串省略。
	if m.VoiceType != "" {
		vt := api.VoiceType(m.VoiceType)
		c.VoiceType = &vt
	}
	// 集号的量词按这一集的库 (「第 3 首」), 与 episodeNo 同给同省略。
	if c.EpisodeNo != nil {
		w := VoiceMeasureWord(api.VoiceType(m.VoiceType))
		c.EpisodeMeasureWord = &w
	}
}

// ===== 各资源 → MediaCard =====

// CardFromAnime 映射动漫。title 的回落规则 (中文 → 日文 → 英文) 在 mediatitle,
// 与「我的」里的卡 (history / favorite 的作品补全) 同一出处。
func CardFromAnime(a *animev1.Anime) api.MediaCard {
	if a == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeAnime,
		MediaId:   a.GetId(),
		Title:     mediatitle.Anime(a),
		CoverUrl:  a.GetCoverUrl(),
	}
	applyMeta(&c, cardmeta.Anime(a))
	return c
}

// CardFromDrama 映射电视剧。title 回落规则 (中文 → 原名) 在 mediatitle。
// backdropUrl 是下游拼好的横版剧照完整 URL, 没有就省略。
func CardFromDrama(d *dramav1.Drama) api.MediaCard {
	if d == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType:   api.MediaTypeDrama,
		MediaId:     d.GetId(),
		Title:       mediatitle.Drama(d),
		CoverUrl:    d.GetCoverUrl(),
		BackdropUrl: strPtr(d.GetBackdropUrl()),
	}
	applyMeta(&c, cardmeta.Drama(d))
	return c
}

// CardFromMovie 映射电影。title 回落规则 (中文 → 原名) 在 mediatitle。
// backdropUrl 是下游拼好的横版剧照完整 URL, 没有就省略。
// 片长的分钟 → 秒换算在 cardmeta.Movie。
func CardFromMovie(m *moviev1.Movie) api.MediaCard {
	if m == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType:   api.MediaTypeMovie,
		MediaId:     m.GetId(),
		Title:       mediatitle.Movie(m),
		CoverUrl:    m.GetCoverUrl(),
		BackdropUrl: strPtr(m.GetBackdropUrl()),
	}
	applyMeta(&c, cardmeta.Movie(m))
	return c
}

// CardFromAV 映射 AV。
//
// ⚠️ title 前缀番号 (code) —— 站内 av 的识别靠番号而非标题, iOS 现有实现同此。
// 番号与不带番号的片名另以 code / workTitle 单独给 (cardmeta.AV), 客户端不必拆 title。
// backdropUrl 是下游拼好的第一张剧照, 没有剧照就省略。片长的分钟 → 秒换算在 cardmeta.AV。
func CardFromAV(a *avv1.AV) api.MediaCard {
	if a == nil {
		return api.MediaCard{}
	}
	title := mediatitle.AV(a)
	c := api.MediaCard{
		MediaType:   api.MediaTypeAv,
		MediaId:     a.GetId(),
		Title:       title,
		CoverUrl:    a.GetCoverUrl(),
		BackdropUrl: strPtr(a.GetBackdropUrl()),
	}
	applyMeta(&c, cardmeta.AV(a))
	return c
}

// CardFromUraAnime 映射里番。不给 TotalEpisodes, 理由见 cardmeta.UraAnime。
// backdropUrl 是下游拼好的第一张剧照, 没有剧照就省略。
func CardFromUraAnime(u *uraanimev1.UraAnime) api.MediaCard {
	if u == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType:   api.MediaTypeUraanime,
		MediaId:     u.GetId(),
		Title:       u.GetTitleJp(),
		CoverUrl:    u.GetCoverUrl(),
		BackdropUrl: strPtr(u.GetBackdropUrl()),
	}
	applyMeta(&c, cardmeta.UraAnime(u))
	return c
}

// CardFromThreed 映射 3D。backdropUrl 是下游拼好的第一张剧照, 没有剧照就省略。
func CardFromThreed(t *threedv1.Threed) api.MediaCard {
	if t == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType:   api.MediaTypeThreed,
		MediaId:     t.GetId(),
		Title:       t.GetTitle(),
		CoverUrl:    t.GetCoverUrl(),
		BackdropUrl: strPtr(t.GetBackdropUrl()),
	}
	applyMeta(&c, cardmeta.Threed(t))
	return c
}

// CardFromClip 映射短剧。
func CardFromClip(c0 *clipv1.Clip) api.MediaCard {
	if c0 == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeClip,
		MediaId:   c0.GetId(),
		Title:     c0.GetTitle(),
		CoverUrl:  c0.GetCoverUrl(),
	}
	applyMeta(&c, cardmeta.Clip(c0))
	return c
}

// CardFromMusicAlbum 映射专辑 (music_album)。
//
// 三处要注意:
//
//	· albumType —— 来自下游那一列。⛔ 不可用 trackCount 推断:
//	  single 的 trackCount 全是 1, 但另有 19 张真专辑也只收了 1 首。
//	· artist 给 artist_display (「许嵩 & 黄龄」), 而【跳转】要用主歌手本名 —— 见 detail 的 facet。
//	· coverUrl 允许空串 = 这张没有封面 (24 张单曲), 客户端画占位徽记, ⛔ 不是数据缺失。
func CardFromMusicAlbum(a *musicv1.Album) api.MediaCard {
	if a == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeAlbum,
		MediaId:   a.GetId(),
		Title:     a.GetTitle(),
		CoverUrl:  a.GetCoverUrl(),
	}
	c.Artist = strPtr(a.GetArtistDisplay())
	c.TotalEpisodes = intPtr(a.GetTrackCount())
	if t := a.GetAlbumType(); t != "" {
		v := api.AlbumType(t)
		c.AlbumType = &v
	}
	c.Year = yearFromDate(a.GetReleaseDate())
	// ⚠️ 按精度截断 —— 只知到年 / 月的给 'YYYY' / 'YYYY-MM' (用户 2026-09-16 裁定), 与详情同一出处。
	c.ReleaseDate = DateByPrecision(a.GetReleaseDate(), a.GetDatePrecision())
	return c
}

// CardFromMusicSong 映射歌曲。
//
// ⭐ 封面取自它所属的第一张专辑; 那张没有封面时是空串 (24 首如此)。
// ⭐ streamUrl 直接给, 这样「随机 N 首」一次请求就能成播放队列 (用户 2026-09-16 裁定),
// ⛔ 不让客户端为每首歌再打一次详情。
func CardFromMusicSong(s *musicv1.Song) api.MediaCard {
	if s == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeSong,
		MediaId:   s.GetId(),
		Title:     s.GetTitle(),
		CoverUrl:  s.GetCoverUrl(),
	}
	c.Artist = strPtr(s.GetArtistDisplay())
	c.DurationSeconds = intPtr(s.GetDuration())
	c.StreamUrl = strPtr(s.GetUrl())
	// ⭐ 歌曲的日期借自所在专辑里最早那张 (下游已选好), 精度规则与专辑相同。
	c.Year = yearFromDate(s.GetReleaseDate())
	c.ReleaseDate = DateByPrecision(s.GetReleaseDate(), s.GetDatePrecision())
	if refs := s.GetAlbums(); len(refs) > 0 {
		out := make([]api.AlbumRef, 0, len(refs))
		for _, r := range refs {
			out = append(out, api.AlbumRef{MediaId: r.GetAlbumId(), Title: r.GetTitle()})
		}
		c.Albums = &out
	}
	return c
}

// yearFromDate 从 'YYYY-MM-DD' / 'YYYY-MM' / 'YYYY' 取年份。取不到返回 nil。
//
// ⚠️ 与 yearOf 的区别: 那个吃 protobuf Timestamp (按 JST 解释), 这个吃【日期字符串】——
// 新表的发行日在下游就是字符串, ⛔ 不经过时区换算, 也就不存在"元旦差一天"的问题。
func yearFromDate(d string) *int {
	if len(d) < 4 {
		return nil
	}
	y, err := strconv.Atoi(d[:4])
	if err != nil || y <= 1 {
		return nil
	}
	return &y
}

// DateByPrecision 按精度截断发行日期 (用户 2026-09-16 裁定)。
//
//	day   → 2008-05-17      month → 2008-05      year → 2008
//
// ⭐ 为什么必须截: 只知道年 / 月的行在库里补了 01-01 / 01, 原样发出去客户端会
// 把《墨尔本，晴》印成「2006 年 1 月 1 日」—— 那不是不精确, 是【说了一件假的事】。
// ⚠️ 精度是空串或认不出来时按 day 处理 (原样给), ⛔ 不猜。
func DateByPrecision(date, precision string) *string {
	if len(date) < 4 {
		return nil
	}
	out := date
	switch precision {
	case "year":
		out = date[:4]
	case "month":
		if len(date) >= 7 {
			out = date[:7]
		}
	}
	return &out
}

// CardFromVoice 映射音声。
//
// ⭐ CoverUrl 【恒为空串】: 音声没有封面, 契约规定空串 = "这一类没有封面",
// 客户端画占位徽记。⛔ 不要为它造占位图 URL —— 那是用假数据满足一个本不该由数据满足的约束。
//
// ⭐ 其余字段 (作者、cast、系列、集号、出品方 maker、季、简介、作品类型、时长) 取自 cardmeta.Voice ——
// 与「我的」里的音声卡 (收藏 / 历史经下游补全) 同一出处。
// ⭐ Description 【只有 voice 带】且是全文: 没有封面, 简介是列表上唯一能说清"这是什么"的东西。
// ⛔ 其余类型不要跟着加 —— 片库一次 8 段 × 6 张, 每张多几百字就是几十 KB, 而卡片不显示它。
func CardFromVoice(v *voicev1.Voice) api.MediaCard {
	if v == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeVoice,
		MediaId:   v.GetId(),
		Title:     v.GetTitle(),
		CoverUrl:  "",
	}
	applyMeta(&c, cardmeta.Voice(v))
	return c
}

// mediaInfoView 是 history / favorite 两个下游各自的 MediaInfo 共有的读法 (两边 proto 同结构、不同类型)。
//
// ⚠️ is_completed 不在其中: 它是 proto3 optional, presence 只在生成代码的 *bool 字段上,
// getter 会把「不给」和「连载中」都读成 false —— 所以由下面两个入口按具体类型取出字段再传入。
type mediaInfoView interface {
	GetTitle() string
	GetCoverUrl() string
	GetBackdropUrl() string
	GetReleaseDate() *timestamppb.Timestamp
	GetAddedAt() *timestamppb.Timestamp
	GetRating() float64
	GetTotalEpisodes() int32
	GetDurationSeconds() int32
	GetCode() string
	GetWorkTitle() string
	GetCast() []string
	GetCastCount() int32
	GetMaker() string
	GetVolume() int32
	GetSeries() string
	GetAuthor() string
	GetEpisodeNo() int32
	GetSeasonNo() int32
	GetVoiceType() string
	GetDescription() string
}

// CardFromHistoryInfo 把 history 补全的作品信息映射成卡 (「我的」里的历史 / 接着看 / 日记)。
//
// mediaID 由调用方给 (关系表里的 media_id 比 MediaInfo.id 可靠)。
// 副标题字段与浏览卡片同一出处 (下游按 cardmeta 取, 这里经 applyMeta 渲染)。
func CardFromHistoryInfo(mt api.MediaType, mediaID int64, info *historyv1.MediaInfo) api.MediaCard {
	if info == nil {
		return api.MediaCard{MediaType: mt, MediaId: mediaID}
	}
	return cardFromMediaInfo(mt, mediaID, info, info.IsCompleted)
}

// CardFromFavoriteInfo 把 favorite 补全的作品信息映射成卡 (「我的」里的收藏)。规则同 CardFromHistoryInfo。
func CardFromFavoriteInfo(mt api.MediaType, mediaID int64, info *favoritev1.MediaInfo) api.MediaCard {
	if info == nil {
		return api.MediaCard{MediaType: mt, MediaId: mediaID}
	}
	return cardFromMediaInfo(mt, mediaID, info, info.IsCompleted)
}

// cardFromMediaInfo 是两个入口的共同部分。
//
// ⛔ 不要在网关里为补齐字段对每条再打一次 media —— 要加字段就加在下游的 MediaInfo 与 cardmeta 里。
func cardFromMediaInfo(mt api.MediaType, mediaID int64, info mediaInfoView, isCompleted *bool) api.MediaCard {
	c := api.MediaCard{
		MediaType:   mt,
		MediaId:     mediaID,
		Title:       info.GetTitle(),
		CoverUrl:    info.GetCoverUrl(),
		BackdropUrl: strPtr(info.GetBackdropUrl()),
	}
	applyMeta(&c, cardmeta.Meta{
		ReleaseDate:     info.GetReleaseDate(),
		AddedAt:         info.GetAddedAt(),
		Rating:          info.GetRating(),
		TotalEpisodes:   info.GetTotalEpisodes(),
		IsCompleted:     isCompleted,
		DurationSeconds: info.GetDurationSeconds(),
		Code:            info.GetCode(),
		WorkTitle:       info.GetWorkTitle(),
		Cast:            info.GetCast(),
		CastCount:       info.GetCastCount(),
		Maker:           info.GetMaker(),
		Volume:          info.GetVolume(),
		Series:          info.GetSeries(),
		Author:          info.GetAuthor(),
		EpisodeNo:       info.GetEpisodeNo(),
		SeasonNo:        info.GetSeasonNo(),
		VoiceType:       info.GetVoiceType(),
		Description:     info.GetDescription(),
	})
	return c
}

// ===== 批量 =====

// CardsFromAnime 批量映射, 跳过 nil。
func CardsFromAnime(in []*animev1.Anime) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromAnime(x))
		}
	}
	return out
}

// CardsFromDrama 批量映射。
func CardsFromDrama(in []*dramav1.Drama) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromDrama(x))
		}
	}
	return out
}

// CardsFromMovie 批量映射。
func CardsFromMovie(in []*moviev1.Movie) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromMovie(x))
		}
	}
	return out
}

// CardsFromAV 批量映射。
func CardsFromAV(in []*avv1.AV) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromAV(x))
		}
	}
	return out
}

// CardsFromUraAnime 批量映射。
func CardsFromUraAnime(in []*uraanimev1.UraAnime) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromUraAnime(x))
		}
	}
	return out
}

// CardsFromThreed 批量映射。
func CardsFromThreed(in []*threedv1.Threed) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromThreed(x))
		}
	}
	return out
}

// CardsFromClip 批量映射。
func CardsFromClip(in []*clipv1.Clip) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromClip(x))
		}
	}
	return out
}

// CardsFromMusicAlbum 批量映射专辑 (新表)。
func CardsFromMusicAlbum(in []*musicv1.Album) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromMusicAlbum(x))
		}
	}
	return out
}

// CardsFromMusicSong 批量映射歌曲。
func CardsFromMusicSong(in []*musicv1.Song) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromMusicSong(x))
		}
	}
	return out
}

// CardsFromVoice 批量映射。
func CardsFromVoice(in []*voicev1.Voice) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromVoice(x))
		}
	}
	return out
}
