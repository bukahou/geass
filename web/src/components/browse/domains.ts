/**
 * 两个内容领域的具体配置。见 domain.ts 的说明。
 */
import {
  browseByFacet,
  getAnimeRelated,
  getAvRelated,
  getClipRelated,
  getDramaRelated,
  getMovieRelated,
  getThreedRelated,
  getUraanimeRelated,
  getVoiceRelated,
  listMediaTags,
  listRatedByType,
  listRecentByType,
  listReleasedByType,
  listTopFacetValues,
  listVoice,
} from "@/api/v2/generated/browse/browse";
import { ListVoiceVoiceType, type FacetField, type MediaType, type RelatedResponse } from "@/api/v2/generated/model";
import type { BrowseOpts, CardShape, Domain, FacetFilter, TypeSource } from "./domain";

/**
 * 普通类型: 最新 = /browse/{type}/recent, 标签 = /browse/{type}/tags, 按标签 = by-facet。
 * withReleased = 配上「最新发布」(/browse/{type}/released) —— 只给发布日数据撑得起的类型。
 * withRated = 配上「按评分」(/browse/{type}/rated) —— 只给后端支持的类型 (anime / movie / drama)。
 */
function standard(
  mediaType: MediaType,
  related: (id: number) => Promise<RelatedResponse>,
  { withReleased = true, withRated = false, card = "poster" }: { withReleased?: boolean; withRated?: boolean; card?: CardShape } = {},
): TypeSource {
  return {
    mediaType,
    card,
    latest: ({ limit, cursor }) => listRecentByType(mediaType, { limit, cursor }),
    released: withReleased ? ({ limit, cursor }) => listReleasedByType(mediaType, { limit, cursor }) : undefined,
    rated: withRated ? ({ limit, cursor }) => listRatedByType(mediaType, { limit, cursor }) : undefined,
    tags: async ({ limit }) => (await listMediaTags(mediaType, { limit }))?.items ?? [],
    byTag: ({ tagId, limit, cursor }) => browseByFacet({ mediaType, field: "tag", value: String(tagId), limit, cursor }),
    related,
  };
}

/**
 * 卡片墙上方的额外筛选维度: 候选 = /browse/{type}/top-facets (作品数倒序, 一次取全), 点一个 = by-facet。
 * ⭐ 计数与 by-facet 同一口径 (合演 / 多人在后端拆开)。
 */
function facetFilter(mediaType: MediaType, field: FacetField): FacetFilter {
  return {
    field,
    options: async () => ((await listTopFacetValues(mediaType, { field, limit: 200 }))?.items ?? []).map((x) => ({ value: x.value, count: x.count })),
    byValue: ({ value, limit, cursor }) => browseByFacet({ mediaType, field, value, limit, cursor }),
  };
}

/**
 * 音声: 最新走 /browse/voice —— ⚠️ 它的顺序是【系列聚合 + 组内集号正序】(用户 2026-09-16 裁定),
 * ⛔ 不是 /browse/voice/recent (那个端点对 voice 明确回 400: 同一类型不该有两种顺序)。
 * 子筛选 有声剧 / 喊麦 用生成的枚举 —— 拼错是编译错误, 而不是运行期"这一类是空的"
 * (契约里 enum 不做运行时校验, 传错值返回空列表而不是 400)。音声页怎么用它们见 private/voice/VoiceCategory。
 */
const voice: TypeSource = {
  mediaType: "voice",
  latest: ({ limit, cursor }) => listVoice({ limit, cursor }),
  tags: async ({ limit }) => (await listMediaTags("voice", { limit }))?.items ?? [],
  byTag: ({ tagId, limit, cursor }) => browseByFacet({ mediaType: "voice", field: "tag", value: String(tagId), limit, cursor }),
  related: getVoiceRelated,
  homeAs: "rows",
  subFilters: [
    { value: ListVoiceVoiceType.audio_drama, labelKey: "audio_drama" },
    { value: ListVoiceVoiceType.hanmai, labelKey: "hanmai" },
  ],
};

function browseHrefFor(base: string) {
  return (type: MediaType, opts?: BrowseOpts) => {
    const q = new URLSearchParams({ type });
    if (opts?.tag) q.set("tag", String(opts.tag));
    return `${base}?${q}`;
  };
}

/** 视频: 首页在 /, 单类浏览在 /video?type= */
export const videoDomain: Domain = {
  key: "video",
  // ⭐ 视频类型的清单与顺序只在这里一份: 顶栏、首页片库统计都从这里读
  types: [
    standard("anime", getAnimeRelated, { withRated: true }),
    standard("movie", getMovieRelated, { withRated: true, card: "landscape" }),
    standard("drama", getDramaRelated, { withRated: true, card: "landscape" }),
  ],
  homeHref: "/",
  browseHref: browseHrefFor("/video"),
};

/**
 * 私密: 首页与单类浏览都在 /private (带 ?type= 即浏览)。
 * ⚠️ 类型顺序是设计定的。⭐ routes.ts 的 workHref 直接读这一组判断作品落到 /private/* —— 这里是前端唯一的一份。
 */
export const privateDomain: Domain = {
  key: "private",
  types: [
    { ...standard("av", getAvRelated, { card: "jacket" }), facet: facetFilter("av", "actress"), castHeadline: true },
    { ...standard("uraanime", getUraanimeRelated, { card: "jacket" }), facet: facetFilter("uraanime", "maker") },
    { ...standard("threed", getThreedRelated, { card: "wide" }), facet: facetFilter("threed", "studio") },
    // ⚠️ 短剧不给「最新发布」: 大部分没有真实发布日 —— 卡片上也因此不写年份 (见 private/cards/cardText.ts)
    { ...standard("clip", getClipRelated, { withReleased: false, card: "wide" }), facet: facetFilter("clip", "actor") },
    voice,
  ],
  homeHref: "/private",
  browseHref: browseHrefFor("/private"),
};
