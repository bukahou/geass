// Package shared 是 v2 网关的公共件: MediaCard 映射、分页游标、facet 常量。
//
// # 为什么 MediaCard 的 mapper 只有这一份
//
// v1 的做法是每种媒体各一套 DTO (Anime / Drama / Movie … 9 套), 客户端要写 9 个
// decoder, 服务端要维护 9 份 mapper —— 而它们 90% 的字段是同一件事。
// v2 把"列表里的一项"收敛成【一个】MediaCard: 共有字段必填, 类型特有的字段可选,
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

	albumv1 "github.com/bukahou/geass/gen/media/album/v1"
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

func intPtr(v int32) *int {
	if v == 0 {
		return nil
	}
	n := int(v)
	return &n
}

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
	y := ts.AsTime().In(jst).Year()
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
	t := ts.AsTime().In(jst)
	if t.Year() <= 1 {
		return nil
	}
	v := t.Format("2006-01-02")
	return &v
}

// jst 是站内所有"日期语义"字段的解释时区。
var jst = time.FixedZone("JST", 9*60*60)

// ===== 各资源 → MediaCard =====

// CardFromAnime 映射动漫。title 取中文标题, 空则回落日文再回落英文 ——
// ⚠️ 回落顺序是产品决定 (界面是中文的), ⛔ 不要改成"取第一个非空"。
func CardFromAnime(a *animev1.Anime) api.MediaCard {
	if a == nil {
		return api.MediaCard{}
	}
	title := a.GetTitleCn()
	if title == "" {
		title = a.GetTitleJp()
	}
	if title == "" {
		title = a.GetTitleEn()
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeAnime,
		MediaId:   a.GetId(),
		Title:     title,
		CoverUrl:  a.GetCoverUrl(),
	}
	c.Year = yearOf(a.GetReleaseDate())
	c.ReleaseDate = DateOf(a.GetReleaseDate())
	c.Rating = ratingPtr(a.GetRating())
	c.TotalEpisodes = intPtr(a.GetTotalEpisodes())
	c.IsCompleted = boolPtr(a.GetIsCompleted())
	return c
}

// CardFromDrama 映射电视剧。
func CardFromDrama(d *dramav1.Drama) api.MediaCard {
	if d == nil {
		return api.MediaCard{}
	}
	title := d.GetTitleCn()
	if title == "" {
		title = d.GetTitleOriginal()
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeDrama,
		MediaId:   d.GetId(),
		Title:     title,
		CoverUrl:  d.GetCoverUrl(),
	}
	c.Year = yearOf(d.GetReleaseDate())
	c.ReleaseDate = DateOf(d.GetReleaseDate())
	c.Rating = ratingPtr(d.GetRating())
	c.TotalEpisodes = intPtr(d.GetTotalEpisodes())
	c.IsCompleted = boolPtr(d.GetIsCompleted())
	return c
}

// CardFromMovie 映射电影。
//
// ⚠️ runtime 是【分钟】(DB 与 proto 都是), 而契约的 durationSeconds 是【秒】——
// 这里换算。契约统一用秒是刻意的: 客户端不必按类型记单位。
func CardFromMovie(m *moviev1.Movie) api.MediaCard {
	if m == nil {
		return api.MediaCard{}
	}
	title := m.GetTitleCn()
	if title == "" {
		title = m.GetTitleOriginal()
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeMovie,
		MediaId:   m.GetId(),
		Title:     title,
		CoverUrl:  m.GetCoverUrl(),
	}
	c.Year = yearOf(m.GetReleaseDate())
	c.ReleaseDate = DateOf(m.GetReleaseDate())
	c.Rating = ratingPtr(m.GetRating())
	c.DurationSeconds = intPtr(m.GetRuntime() * 60)
	return c
}

// CardFromAV 映射 AV。
//
// ⚠️ title 前缀番号 (code) —— 站内 av 的识别靠番号而非标题, iOS 现有实现同此。
// duration 是分钟, 换算成秒。
func CardFromAV(a *avv1.AV) api.MediaCard {
	if a == nil {
		return api.MediaCard{}
	}
	title := a.GetTitle()
	if code := a.GetCode(); code != "" {
		if title == "" {
			title = code
		} else {
			title = code + " " + title
		}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeAv,
		MediaId:   a.GetId(),
		Title:     title,
		CoverUrl:  a.GetCoverUrl(),
	}
	c.Year = yearOf(a.GetReleaseDate())
	c.ReleaseDate = DateOf(a.GetReleaseDate())
	c.DurationSeconds = intPtr(a.GetDuration() * 60)
	return c
}

// CardFromUraAnime 映射里番。
func CardFromUraAnime(u *uraanimev1.UraAnime) api.MediaCard {
	if u == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeUraanime,
		MediaId:   u.GetId(),
		Title:     u.GetTitleJp(),
		CoverUrl:  u.GetCoverUrl(),
	}
	c.Year = yearOf(u.GetReleaseDate())
	c.ReleaseDate = DateOf(u.GetReleaseDate())
	// ⛔ 里番【不给】TotalEpisodes —— 2026-09-12 起 DB 的 episodes 列已删除
	// (重建前 186 行全是 1, 是个恒定值)。
	//
	// ⚠️⚠️ 谁想拿 volume 顶上先停一下: volume 是【第几卷】, TotalEpisodes 是【共几集】——
	// 一个是序号一个是总数, 连量纲都不是一个。映过去的后果是界面上出现
	// "看到 EP 01 / 3" 而那个 3 是第三卷 ⇒ 那不是不精确, 是【说了一件假的事】。
	// ⭐ 省略是安全的: 客户端五处用它的地方全是 if total > 0 的展示文案。
	c.DurationSeconds = intPtr(u.GetDuration() * 60)
	return c
}

// CardFromThreed 映射 3D。
func CardFromThreed(t *threedv1.Threed) api.MediaCard {
	if t == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeThreed,
		MediaId:   t.GetId(),
		Title:     t.GetTitle(),
		CoverUrl:  t.GetCoverUrl(),
	}
	c.Year = yearOf(t.GetReleaseDate())
	c.ReleaseDate = DateOf(t.GetReleaseDate())
	c.TotalEpisodes = intPtr(t.GetTotalEpisodes())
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
	c.Year = yearOf(c0.GetReleaseDate())
	c.ReleaseDate = DateOf(c0.GetReleaseDate())
	c.TotalEpisodes = intPtr(c0.GetTotalEpisodes())
	return c
}

// CardFromAlbum 映射专辑。
func CardFromAlbum(a *albumv1.Album) api.MediaCard {
	if a == nil {
		return api.MediaCard{}
	}
	c := api.MediaCard{
		MediaType: api.MediaTypeAlbum,
		MediaId:   a.GetId(),
		Title:     a.GetTitle(),
		CoverUrl:  a.GetCoverUrl(),
	}
	c.Year = yearOf(a.GetReleaseDate())
	c.ReleaseDate = DateOf(a.GetReleaseDate())
	c.Artist = strPtr(a.GetArtist())
	return c
}

// CardFromMusicAlbum 映射专辑 —— ⭐ 读【新表】的那一套 (music_album)。
//
// ⚠️ 与 CardFromAlbum (旧表 albums) 并存: 那个只给 v1 (web 在用), 本函数只给 v2。
// 旧表以后要删, 那时两者一并收敛。⛔ 在那之前不要把它们合并。
//
// 三处与旧表不同:
//
//	· albumType —— 旧表根本没有这一列。⛔ 不可用 trackCount 推断:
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
		v := api.MediaCardAlbumType(t)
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
	c.DurationSeconds = intPtr(v.GetDurationSec())
	c.Author = strPtr(v.GetAuthor())
	c.Series = strPtr(v.GetSeries())
	c.EpisodeNo = intPtr(v.GetEpisodeNo())
	c.Description = strPtr(v.GetDescription())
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

// CardsFromAlbum 批量映射。
func CardsFromAlbum(in []*albumv1.Album) []api.MediaCard {
	out := make([]api.MediaCard, 0, len(in))
	for _, x := range in {
		if x != nil {
			out = append(out, CardFromAlbum(x))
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
