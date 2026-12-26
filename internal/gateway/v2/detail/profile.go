package detail

import (
	"net/url"
	"strconv"

	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// profile 是作品页右侧「资料」与「演职员」那一块 —— anime / drama / movie 与私密的 av / uraanime / threed / clip 给。
//
// ⭐ 行的顺序与有无由这里定 (契约: 客户端照着从上到下画, 不自己挑、不排序)。
// 「哪一行 / 哪个人可点」只看 shared.FacetSupported 那张表, ⛔ 这里不另写一份。
type profile struct {
	altTitles []string
	tagline   string
	info      []api.DetailInfoRow
	credits   []api.Credit
}

// ===== 三个类型 =====

// animeProfile 动画: 别名是日文名、英文名; 演职员是工作室与导演。
func animeProfile(a *animev1.Anime, title string) profile {
	b := infoBuilder{mt: api.MediaTypeAnime, mainTitle: title}
	b.title(api.DetailInfoKeyTitleJp, a.GetTitleJp())
	b.title(api.DetailInfoKeyTitleEn, a.GetTitleEn())
	b.text(api.DetailInfoKeyFormat, a.GetAnimeType(), "")
	b.season(a.GetSeason())
	b.date(api.DetailInfoKeyPremiered, a.GetReleaseDate())
	b.episodes(a.GetTotalEpisodes())
	b.text(api.DetailInfoKeyStudio, a.GetStudio(), api.FacetFieldStudio)
	// by-facet 不支持 anime + director, 所以这一行不可点 (FacetFieldIfSupported 返回 nil)。
	b.text(api.DetailInfoKeyDirector, a.GetDirector(), api.FacetFieldDirector)
	b.rating(a.GetRating())
	return profile{
		altTitles: altTitles(title, a.GetTitleJp(), a.GetTitleEn()),
		info:      b.rows,
		credits: credits(api.MediaTypeAnime,
			creditGroup{api.CreditRoleStudio, nonEmpty(a.GetStudio())},
			creditGroup{api.CreditRoleDirector, nonEmpty(a.GetDirector())},
		),
	}
}

// dramaProfile 剧集: 别名是原名; 演职员是导演与主演 (都是逗号多值)。
func dramaProfile(d *dramav1.Drama, title string) profile {
	b := infoBuilder{mt: api.MediaTypeDrama, mainTitle: title}
	b.title(api.DetailInfoKeyTitleOriginal, d.GetTitleOriginal())
	b.text(api.DetailInfoKeyFormat, d.GetDramaType(), "")
	b.count(api.DetailInfoKeySeasonNumber, d.GetSeasonNumber())
	b.date(api.DetailInfoKeyPremiered, d.GetReleaseDate())
	b.date(api.DetailInfoKeyEnded, d.GetEndDate())
	b.episodes(d.GetTotalEpisodes())
	b.minutes(api.DetailInfoKeyEpisodeRuntime, d.GetEpisodeRuntime())
	b.multi(api.DetailInfoKeyDirector, api.DetailInfoKindText, d.GetDirector(), api.FacetFieldDirector)
	b.multi(api.DetailInfoKeyCountry, api.DetailInfoKindRegion, d.GetCountry(), api.FacetFieldCountry)
	b.rating(d.GetRating())
	return profile{
		altTitles: altTitles(title, d.GetTitleOriginal()),
		info:      b.rows,
		credits: credits(api.MediaTypeDrama,
			creditGroup{api.CreditRoleDirector, splitAll(d.GetDirector())},
			creditGroup{api.CreditRoleActor, splitAll(d.GetActors())},
		),
	}
}

// movieProfile 电影: 别名是原名; 有宣传语与 IMDb; 演职员是导演、编剧、主演 (都是逗号多值)。
func movieProfile(m *moviev1.Movie, title string) profile {
	b := infoBuilder{mt: api.MediaTypeMovie, mainTitle: title}
	b.title(api.DetailInfoKeyTitleOriginal, m.GetTitleOriginal())
	b.date(api.DetailInfoKeyReleased, m.GetReleaseDate())
	b.minutes(api.DetailInfoKeyRuntime, m.GetRuntime())
	b.multi(api.DetailInfoKeyDirector, api.DetailInfoKindText, m.GetDirector(), api.FacetFieldDirector)
	// FacetField 里没有 writer, 编剧这一行不可点。
	b.multi(api.DetailInfoKeyWriter, api.DetailInfoKindText, m.GetWriters(), "")
	b.multi(api.DetailInfoKeyCountry, api.DetailInfoKindRegion, m.GetCountry(), api.FacetFieldCountry)
	b.language(m.GetLanguage())
	b.text(api.DetailInfoKeyResolution, m.GetResolution(), "")
	b.rating(m.GetRating())
	b.imdb(m.GetImdbId())
	return profile{
		altTitles: altTitles(title, m.GetTitleOriginal()),
		tagline:   m.GetTagline(),
		info:      b.rows,
		credits: credits(api.MediaTypeMovie,
			creditGroup{api.CreditRoleDirector, splitAll(m.GetDirector())},
			creditGroup{api.CreditRoleWriter, splitAll(m.GetWriters())},
			creditGroup{api.CreditRoleActor, splitAll(m.GetActors())},
		),
	}
}

// ===== 私密类型 =====

// avProfile AV: 番号、主演、厂牌、品牌、系列、导演、发行、片长; 演职员是主演 (可点去主演页)。
// 没有别名 (title_en 是数据源的机翻英文, 不当别名)。
func avProfile(a *avv1.AV) profile {
	b := infoBuilder{mt: api.MediaTypeAv}
	b.text(api.DetailInfoKeyCode, a.GetCode(), "")
	b.multi(api.DetailInfoKeyActress, api.DetailInfoKindText, a.GetActress(), api.FacetFieldActress)
	b.text(api.DetailInfoKeyMaker, a.GetMaker(), api.FacetFieldMaker)
	b.text(api.DetailInfoKeyLabel, a.GetLabel(), api.FacetFieldLabel)
	b.text(api.DetailInfoKeySeries, a.GetSeries(), api.FacetFieldSeries)
	b.text(api.DetailInfoKeyDirector, a.GetDirector(), api.FacetFieldDirector)
	b.date(api.DetailInfoKeyReleased, a.GetReleaseDate())
	b.minutes(api.DetailInfoKeyRuntime, a.GetDuration())
	return profile{
		info:    b.rows,
		credits: credits(api.MediaTypeAv, creditGroup{api.CreditRoleActor, splitAll(a.GetActress())}),
	}
}

// uraAnimeProfile 里番: 制作、品牌、系列与卷号、发行、片长、清晰度; 没有演职员。
func uraAnimeProfile(u *uraanimev1.UraAnime) profile {
	b := infoBuilder{mt: api.MediaTypeUraanime}
	b.text(api.DetailInfoKeyMaker, u.GetMaker(), api.FacetFieldMaker)
	b.text(api.DetailInfoKeyLabel, u.GetLabel(), api.FacetFieldLabel)
	b.text(api.DetailInfoKeySeries, u.GetSeries(), api.FacetFieldSeries)
	b.count(api.DetailInfoKeyVolume, u.GetVolume())
	b.date(api.DetailInfoKeyReleased, u.GetReleaseDate())
	b.minutes(api.DetailInfoKeyRuntime, u.GetDuration())
	b.text(api.DetailInfoKeyResolution, u.GetResolution(), "")
	return profile{info: b.rows}
}

// threedProfile 3D: 工作室、系列、发行、集数; 没有演职员。
func threedProfile(t *threedv1.Threed) profile {
	b := infoBuilder{mt: api.MediaTypeThreed}
	b.text(api.DetailInfoKeyStudio, t.GetStudio(), api.FacetFieldStudio)
	b.text(api.DetailInfoKeySeries, t.GetSeries(), api.FacetFieldSeries)
	b.date(api.DetailInfoKeyReleased, t.GetReleaseDate())
	b.episodes(t.GetTotalEpisodes())
	return profile{info: b.rows}
}

// clipProfile 短剧: 集数; 没有演职员。⛔ 不给发行日 (短剧的发行日不可靠)。
// ⛔ 不给出演 (资料行与演职员都不给): 出演几乎都是同一个人, 组合筛选不收这个维度 (browse 的能力表),
// 作品页上可点的维度要能带进组合筛选。
func clipProfile(c *clipv1.Clip) profile {
	b := infoBuilder{mt: api.MediaTypeClip}
	b.episodes(c.GetTotalEpisodes())
	return profile{info: b.rows}
}

// ===== 别名 =====

// altTitles 按给定顺序收集别名: 空的、与主标题 (card.title) 相同的、与前面重复的都不放。
// 没有时返回 nil (契约: 省略字段)。
func altTitles(title string, candidates ...string) []string {
	var out []string
	seen := map[string]bool{title: true}
	for _, c := range candidates {
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

// ===== 资料行 =====

// infoBuilder 按调用顺序攒资料行; 没有值的行不出。
type infoBuilder struct {
	mt        api.MediaType
	mainTitle string // 主标题: 与它相同的标题行不出 (那一行等于什么也没说)
	rows      []api.DetailInfoRow
}

func (b *infoBuilder) add(key api.DetailInfoKey, kind api.DetailInfoKind, value string) *api.DetailInfoRow {
	b.rows = append(b.rows, api.DetailInfoRow{Key: key, Kind: kind, Value: value})
	return &b.rows[len(b.rows)-1]
}

// title 标题行: 空的、与主标题相同的不出。
func (b *infoBuilder) title(key api.DetailInfoKey, v string) {
	if v == "" || v == b.mainTitle {
		return
	}
	b.add(key, api.DetailInfoKindText, v)
}

// text 单值文本行。field 非空且 by-facet 支持 (b.mt, field) 时这一行可点。
func (b *infoBuilder) text(key api.DetailInfoKey, v string, field api.FacetField) {
	if v == "" {
		return
	}
	b.add(key, api.DetailInfoKindText, v).FacetField = b.facetField(field)
}

// multi 逗号多值行 (拆法同 multiFacet 的 splitAll): value 是第一个, values 是全部 (只有一个时不带)。
func (b *infoBuilder) multi(key api.DetailInfoKey, kind api.DetailInfoKind, raw string, field api.FacetField) {
	vals := splitAll(raw)
	if len(vals) == 0 {
		return
	}
	row := b.add(key, kind, vals[0])
	if len(vals) > 1 {
		row.Values = &vals
	}
	row.FacetField = b.facetField(field)
}

func (b *infoBuilder) facetField(field api.FacetField) *api.FacetField {
	if field == "" {
		return nil
	}
	return shared.FacetFieldIfSupported(b.mt, field)
}

// episodes 集数行: 两集以上才出 —— 只有一集的作品写「1 集」不提供任何信息 (所有类型同一规则)。
func (b *infoBuilder) episodes(n int32) {
	if n <= 1 {
		return
	}
	b.count(api.DetailInfoKeyEpisodes, n)
}

// count 整数行 (第几季 / 卷号 / 集数), <= 0 = 不知道, 不出。
func (b *infoBuilder) count(key api.DetailInfoKey, n int32) {
	if n <= 0 {
		return
	}
	b.add(key, api.DetailInfoKindCount, strconv.Itoa(int(n)))
}

// minutes 分钟数行 (片长 / 单集时长), <= 0 = 不知道, 不出。
func (b *infoBuilder) minutes(key api.DetailInfoKey, n int32) {
	if n <= 0 {
		return
	}
	b.add(key, api.DetailInfoKindMinutes, strconv.Itoa(int(n)))
}

// date 日期行, 按 JST 取 'YYYY-MM-DD' (与卡片的 releaseDate 同一个 DateOf)。
func (b *infoBuilder) date(key api.DetailInfoKey, ts *timestamppb.Timestamp) {
	if !shared.ReleaseDateReliable(b.mt) {
		return
	}
	if d := shared.DateOf(ts); d != nil {
		b.add(key, api.DetailInfoKindDate, *d)
	}
}

// season 动画的首播季度: 下游的 "2023夏" 转成契约的 "2023-summer"; 转不出来就不出这一行。
func (b *infoBuilder) season(key string) {
	year, season, ok := shared.ParseSeasonKey(key)
	if !ok {
		return
	}
	b.add(api.DetailInfoKeyAnimeSeason, api.DetailInfoKindSeason, strconv.Itoa(year)+"-"+season)
}

// rating 评分行, 一位小数; 0 = 无评分 (与卡片的 ratingPtr 同一判据), 不出。
func (b *infoBuilder) rating(v float64) {
	if v == 0 {
		return
	}
	b.add(api.DetailInfoKeyRating, api.DetailInfoKindRating, strconv.FormatFloat(v, 'f', 1, 64))
}

// languageCodes 把库里沿用数据源 (TMDb 的 original_language) 的写法换成 BCP 47。
//
// TMDb 用 "cn" 表示粤语, 那不是任何标准里的语言码 (ISO 639-1 里没有 cn);
// 粤语的 BCP 47 写法是 "yue"。其余取值 (en / zh / ja / ko …) 本来就是 ISO 639-1, 原样发。
var languageCodes = map[string]string{"cn": "yue"}

// language 语言行 (BCP 47)。
func (b *infoBuilder) language(code string) {
	if code == "" {
		return
	}
	if std, ok := languageCodes[code]; ok {
		code = std
	}
	b.add(api.DetailInfoKeyLanguage, api.DetailInfoKindLanguage, code)
}

// imdb IMDb 行: value 是编号, href 是站外链接。
//
// ⚠️ 编号不像 IMDb 作品编号 (tt + 数字) 时不出这一行 —— 链到一个不存在的页面比不给更糟。
func (b *infoBuilder) imdb(id string) {
	if !isIMDbTitleID(id) {
		return
	}
	href := imdbTitleURL(id)
	b.add(api.DetailInfoKeyImdb, api.DetailInfoKindLink, id).Href = &href
}

// imdbTitleURL 由 net/url 构造 https://www.imdb.com/title/<编号>/ (末尾的 / 是 IMDb 的规范写法)。
func imdbTitleURL(id string) string {
	base := url.URL{Scheme: "https", Host: "www.imdb.com"}
	return base.JoinPath("title", id, "/").String()
}

func isIMDbTitleID(id string) bool {
	if len(id) < 3 || id[:2] != "tt" {
		return false
	}
	for _, c := range id[2:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ===== 演职员 =====

// creditGroup 某个身份下的一组名字 (顺序即原顺序)。
type creditGroup struct {
	role  api.CreditRole
	names []string
}

// roleFacet 每个身份对应的 by-facet 维度; 编剧没有 (FacetField 里没有 writer)。
var roleFacet = map[api.CreditRole]api.FacetField{
	api.CreditRoleStudio:   api.FacetFieldStudio,
	api.CreditRoleDirector: api.FacetFieldDirector,
	api.CreditRoleActor:    api.FacetFieldActor,
}

// roleFacetByType 个别类型的身份落在另一个维度上: av 的主演按 actress 跳 (那是 av 的人名维度)。
// ⭐ 身份仍是 actor —— CreditRole 里没有 actress, 加值要先发认识它的客户端 (见契约 CreditRole)。
//
//mediatype:overrides -- 没写的类型用 roleFacet
var roleFacetByType = map[api.MediaType]map[api.CreditRole]api.FacetField{
	api.MediaTypeAv: {api.CreditRoleActor: api.FacetFieldActress},
}

// facetOfRole 这个类型里这个身份对应的 by-facet 维度。
func facetOfRole(mt api.MediaType, r api.CreditRole) (api.FacetField, bool) {
	if f, ok := roleFacetByType[mt][r]; ok {
		return f, true
	}
	f, ok := roleFacet[r]
	return f, ok
}

// credits 把各身份的名字合成演职员表。
//
// ⭐ 调用方按 工作室 → 导演 → 编剧 → 主演 的顺序给组; 同名合并成一条 (一人多职),
// 它的 roles 因此也是这个顺序; 整体顺序按每人第一次出现的位置, 同一身份内保持原顺序。
// facetField: 这个人的身份里第一个 by-facet 支持的维度 (shared.FacetSupported 那张表); 都不支持就不给。
// 没有任何人时返回 nil (契约: 省略字段)。
func credits(mt api.MediaType, groups ...creditGroup) []api.Credit {
	var out []api.Credit
	index := map[string]int{}
	for _, g := range groups {
		for _, name := range g.names {
			i, ok := index[name]
			if !ok {
				index[name] = len(out)
				out = append(out, api.Credit{Name: name, Roles: []api.CreditRole{g.role}})
				continue
			}
			if !hasRole(out[i].Roles, g.role) {
				out[i].Roles = append(out[i].Roles, g.role)
			}
		}
	}
	for i := range out {
		for _, r := range out[i].Roles {
			if f, ok := facetOfRole(mt, r); ok && shared.FacetSupported(mt, f) {
				out[i].FacetField = &f
				break
			}
		}
	}
	return out
}

func hasRole(roles []api.CreditRole, r api.CreditRole) bool {
	for _, x := range roles {
		if x == r {
			return true
		}
	}
	return false
}

// nonEmpty 单值列 → 名字列表 (空串 → 没有人)。
func nonEmpty(v string) []string {
	if v == "" {
		return nil
	}
	return []string{v}
}
