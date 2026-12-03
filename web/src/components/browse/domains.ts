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
  listAvActresses,
  listMediaTags,
  listRatedByType,
  listRecentByType,
  listReleasedByType,
  listVoice,
} from "@/api/v2/generated/browse/browse";
import { ListMediaTagsVoiceType, ListVoiceVoiceType, type MediaType, type RelatedResponse } from "@/api/v2/generated/model";
import type { BrowseOpts, CardShape, Domain, TypeSource } from "./domain";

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
 * 音声: 最新走 /browse/voice —— ⚠️ 它的顺序是【系列聚合 + 组内集号正序】(用户 2026-09-16 裁定),
 * ⛔ 不是 /browse/voice/recent (那个端点对 voice 明确回 400: 同一类型不该有两种顺序)。
 * 子筛选 音声 / 喊麦 用生成的枚举 —— 拼错是编译错误, 而不是运行期"这一类是空的"
 * (契约里 enum 不做运行时校验, 传错值返回空列表而不是 400)。
 */
const voice: TypeSource = {
  mediaType: "voice",
  latest: ({ limit, cursor, sub }) =>
    listVoice({ limit, cursor, voiceType: sub ? (sub as ListVoiceVoiceType) : undefined }),
  tags: async ({ limit, sub }) =>
    (await listMediaTags("voice", { limit, voiceType: sub ? (sub as ListMediaTagsVoiceType) : undefined }))?.items ?? [],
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
    {
      ...standard("av", getAvRelated, { card: "cover" }),
      // ⭐ 主演: 合演已在后端拆开, 按钮的数量与点进去的部数同一口径 (by-facet field=actress)
      facet: {
        key: "actress",
        options: async () =>
          ((await listAvActresses({ limit: 200 }))?.items ?? []).map((a) => ({ value: a.name, count: a.count })),
        byValue: ({ value, limit, cursor }) => browseByFacet({ mediaType: "av", field: "actress", value, limit, cursor }),
      },
    },
    standard("uraanime", getUraanimeRelated, { card: "cover" }),
    standard("threed", getThreedRelated, { card: "cover" }),
    // ⚠️ 短剧暂不给「最新发布」: 大部分没有真实发布日, 等有了再开
    standard("clip", getClipRelated, { withReleased: false, card: "cover" }),
    voice,
  ],
  homeHref: "/private",
  browseHref: browseHrefFor("/private"),
};
