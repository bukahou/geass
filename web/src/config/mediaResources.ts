/**
 * ========================================
 * 6 个视频资源的差异点配置 (≈ iOS VideoResources.swift)
 * ========================================
 * 共性逻辑 (banner/筛选/网格/分页/详情弹窗/播放) 在 MediaListPage,
 * 这里只写各资源的取数与映射。页面文件缩为 3 行包装。
 *
 * 可组合资源 (anime/drama/av/ura): 一个 query* 调用, keyword+tag+extra 全维度 AND。
 * 独立端点资源 (threed/clip): fetchPage 内部裁决互斥 (keyword > tag > actor > 排行)。
 */
import { queryAnime, getAnimeById, incrementAnimeView, queryAnimeUsedYears, type AnimeQueryInput } from "@/api/anime";
import { queryDrama, getDramaById, incrementDramaView, listDramaUsedCountries, queryDramaUsedYears, type DramaQueryInput } from "@/api/drama";
import { queryAv, getAvById, incrementAvView, getAvActresses, type AvQueryInput } from "@/api/av";
import { queryUraAnime, getUraAnimeById, incrementUraAnimeView, getUraAnimeReleaseYears, type UraAnimeQueryInput } from "@/api/ura-anime";
import { rankThreed, searchThreed, listThreedByTags, getThreedDetail, incrementThreedView } from "@/api/threed";
import { rankClip, searchClip, listClipByTags, listClipByActor, getClipDetail, incrementClipView, getClipUsedActors } from "@/api/clip";
import {
  rankMovie, searchMovie, listMovieByTags, listMovieByDirector, listMovieByActor,
  listMovieByCountry, listMovieByYear, getMovieDetail, incrementMovieView,
  getMovieUsedDirectors, getMovieUsedActors, getMovieUsedCountries, getMovieUsedYears,
} from "@/api/movie";
import {
  getAnimeUsedTags, getDramaUsedTags, getAvUsedTags,
  getUraAnimeUsedTags, getThreedUsedTags, getClipUsedTags, getMovieUsedTags,
} from "@/api/tag";
import {
  animeDetailToMediaItem, dramaDetailToMediaItem, avDetailToMediaItem,
  uraAnimeDetailToMediaItem, threedDetailToMediaItem, clipDetailToMediaItem, movieDetailToMediaItem,
} from "@/utils/mediaAdapter";
import { buildCoverUrl } from "@/utils/media-url";
import { episodeBadge, multiEpisodeBadge, runtimeBadge } from "@/utils/mediaBadge";
import type { MediaType } from "@/types/media";
import type { BaseMediaInfo } from "@/types/media";
import type { MediaResourceConfig, MediaListQuery } from "./mediaResourceTypes";

// ========== 共享 ==========

const SORT_OPTIONS = [
  { key: "release", labelZh: "最新", labelJa: "最新" },
  { key: "view", labelZh: "最多观看", labelJa: "再生数" },
  { key: "favorite", labelZh: "最多收藏", labelJa: "お気に入り" },
];

/** 评分档: 仅全量有评分且 API 支持 rating 排序的资源 (anime / drama / movie) 追加 */
const RATING_SORT = { key: "rating", labelZh: "评分最高", labelJa: "高評価" };

const banners = (prefix: string, count: number) =>
  Array.from({ length: count }, (_, i) => `/banners/${prefix}-0${i + 1}.webp`);

/**
 * 卡片展示的富字段 (各资源按需 opt-in, 缺省即不渲染)。
 *
 * 收进对象而非继续加位置参数: 二者互相独立, 有 badge 无 rating 的资源
 * (drama/av/ura/threed/clip) 若用位置参数就得写 `card(..., undefined, badge)`,
 * 占位符既难读又容易错位。
 */
interface CardExtras {
  /** 评分 0-10。0 与 null 同义 (无评分)。 */
  rating?: number | null;
  /** 封面右下角角标, 由 utils/mediaBadge.ts 构造。 */
  badge?: string;
}

function card(
  id: number, cn: string, jp: string | undefined,
  cover: string | undefined, mediaType: MediaType,
  view?: number | null, fav?: number | null,
  extras?: CardExtras
): BaseMediaInfo {
  return {
    id, cnName: cn, jpName: jp || cn,
    imageURL: buildCoverUrl(cover, mediaType),
    viewCount: view ?? 0, favoriteCount: fav ?? 0,
    // 0 与 null 同义 (无评分), 一律转 undefined 让卡片不渲染角标
    rating: extras?.rating || undefined,
    badge: extras?.badge,
  };
}

const orDefined = (s: string | null | undefined) => (s ? s : undefined);

// ========== anime ==========

const animeResource: MediaResourceConfig = {
  key: "anime", titleZh: "动漫", titleJa: "アニメ",
  requiredPermission: null, cardLayout: "poster", bannerImages: banners("anime", 5),
  sortOptions: [...SORT_OPTIONS, RATING_SORT],
  extraFilters: [
    { key: "year", labelZh: "年份", labelJa: "年", loadOptions: async () => (await queryAnimeUsedYears()) ?? [] },
  ],
  fetchPage: async (q: MediaListQuery, page, pageSize) => {
    const p = await queryAnime({
      keyword: orDefined(q.keyword), tagIds: q.tagId ? [q.tagId] : undefined,
      year: orDefined(q.extra.year), order: q.sort as AnimeQueryInput["order"], page, pageSize,
    });
    return (p.list ?? []).map((a) => card(a.id, a.titleCn, a.titleJp, a.coverUrl, "anime", a.viewCount, a.favoriteCount,
      { rating: a.rating, badge: episodeBadge(a.totalEpisodes, a.isCompleted, "话") }));
  },
  fetchUsedTags: getAnimeUsedTags,
  fetchDetail: async (id, tagNames) => {
    const d = await getAnimeById(id);
    return {
      item: animeDetailToMediaItem(d, tagNames(d.tagIds ?? [])),
      episodeUrls: new Map((d.episodes ?? []).map((e) => [e.episodeNum, e.url])),
    };
  },
  incrementView: incrementAnimeView,
};

// ========== drama ==========

const dramaResource: MediaResourceConfig = {
  key: "drama", titleZh: "影视剧", titleJa: "ドラマ",
  requiredPermission: null, cardLayout: "poster", bannerImages: banners("drama", 4),
  sortOptions: [...SORT_OPTIONS, RATING_SORT],
  extraFilters: [
    { key: "country", labelZh: "地区", labelJa: "地域", loadOptions: listDramaUsedCountries },
    { key: "year", labelZh: "年份", labelJa: "年", loadOptions: async () => (await queryDramaUsedYears()) ?? [] },
  ],
  fetchPage: async (q, page, pageSize) => {
    const p = await queryDrama({
      keyword: orDefined(q.keyword), tagIds: q.tagId ? [q.tagId] : undefined,
      country: orDefined(q.extra.country), year: orDefined(q.extra.year),
      order: q.sort as DramaQueryInput["order"], page, pageSize,
    });
    return (p.list ?? []).map((d) => card(d.id, d.titleCn, d.titleOriginal, d.coverUrl, "drama", d.viewCount, d.favoriteCount,
      { rating: d.rating, badge: episodeBadge(d.totalEpisodes, d.isCompleted, "集") }));
  },
  fetchUsedTags: getDramaUsedTags,
  fetchDetail: async (id, tagNames) => {
    const d = await getDramaById(id);
    return {
      item: dramaDetailToMediaItem(d, tagNames(d.tagIds ?? [])),
      episodeUrls: new Map((d.episodes ?? []).map((e) => [e.episodeNum, e.url])),
    };
  },
  incrementView: incrementDramaView,
};

// ========== av (成人, 需 content:adult) ==========

const avResource: MediaResourceConfig = {
  key: "av", titleZh: "AV", titleJa: "AV",
  // 2026-08-23 起封面为 DMM 封套横版 800×538 (≈3:2), 用 wide 档零裁切
  requiredPermission: "content:adult", cardLayout: "wide", bannerImages: banners("av", 5),
  sortOptions: SORT_OPTIONS,
  extraFilters: [
    { key: "actress", labelZh: "主演", labelJa: "出演", loadOptions: getAvActresses },
  ],
  fetchPage: async (q, page, pageSize) => {
    const p = await queryAv({
      keyword: orDefined(q.keyword), tagIds: q.tagId ? [q.tagId] : undefined,
      actress: orDefined(q.extra.actress), order: q.sort as AvQueryInput["order"], page, pageSize,
    });
    return (p.list ?? []).map((a) => card(a.id, a.title ?? a.code ?? String(a.id), a.code, a.coverUrl, "av", a.viewCount, a.favoriteCount,
      { badge: runtimeBadge(a.duration) }));
  },
  fetchUsedTags: getAvUsedTags,
  fetchDetail: async (id, tagNames) => {
    const d = await getAvById(id);
    return {
      item: avDetailToMediaItem(d, tagNames(d.tagIds ?? [])),
      episodeUrls: new Map([[1, d.url]]),
    };
  },
  incrementView: incrementAvView,
};

// ========== ura_anime 里番 (成人, 需 content:adult) ==========

const uraAnimeResource: MediaResourceConfig = {
  key: "ura_anime", titleZh: "里番", titleJa: "裏アニメ",
  requiredPermission: "content:adult", cardLayout: "poster", bannerImages: banners("lifan", 5),
  sortOptions: SORT_OPTIONS,
  extraFilters: [
    { key: "year", labelZh: "年份", labelJa: "年", loadOptions: getUraAnimeReleaseYears },
  ],
  fetchPage: async (q, page, pageSize) => {
    const p = await queryUraAnime({
      keyword: orDefined(q.keyword), tagIds: q.tagId ? [q.tagId] : undefined,
      year: orDefined(q.extra.year), order: q.sort as UraAnimeQueryInput["order"], page, pageSize,
    });
    return (p.list ?? []).map((u) => card(u.id, u.titleJp, u.series, u.coverUrl, "ura_anime", u.viewCount, u.favoriteCount,
      // 里番 186 部 episodes 全为 1 (单话 OVA 为主), 仅多话才出角标, 否则每张卡都挂 "1话" 是噪声
      { badge: multiEpisodeBadge(u.episodes ?? 0, "话") }));
  },
  fetchUsedTags: getUraAnimeUsedTags,
  fetchDetail: async (id, tagNames) => {
    const d = await getUraAnimeById(id);
    return {
      item: uraAnimeDetailToMediaItem(d, tagNames(d.tagIds ?? [])),
      episodeUrls: new Map([[1, d.url]]),
    };
  },
  incrementView: incrementUraAnimeView,
};

// ========== threed 3D (成人, 需 content:adult; 独立端点, 维度互斥) ==========

const threedResource: MediaResourceConfig = {
  key: "threed", titleZh: "3D", titleJa: "3D",
  requiredPermission: "content:adult", cardLayout: "landscape", bannerImages: banners("threed", 5),
  sortOptions: SORT_OPTIONS,
  extraFilters: [],
  fetchPage: async (q, page, pageSize) => {
    // 互斥裁决: keyword > tag > 排行 (threed 端点不可组合)
    const p = q.keyword
      ? await searchThreed({ keyword: q.keyword, page, pageSize })
      : q.tagId
        ? await listThreedByTags({ tagIds: [q.tagId], page, pageSize })
        : await rankThreed({ order: q.sort as never, page, pageSize });
    return (p.list ?? []).map((t) => card(t.id, t.title, t.title, t.coverUrl, "threed", t.viewCount, t.favoriteCount,
      { badge: multiEpisodeBadge(t.totalEpisodes, "话") }));
  },
  fetchUsedTags: getThreedUsedTags,
  fetchDetail: async (id, tagNames) => {
    const d = await getThreedDetail({ id });
    const item = threedDetailToMediaItem(d, tagNames(d.tagIds ?? []));
    item.imageURL = buildCoverUrl(d.threed.coverUrl, "threed");
    return { item, episodeUrls: new Map((d.episodes ?? []).map((e) => [e.num, e.url])) };
  },
  incrementView: (id) => incrementThreedView({ id }),
};

// ========== clip 短剧 (成人, 需 content:adult; 独立端点, 维度互斥) ==========

const clipResource: MediaResourceConfig = {
  key: "clip", titleZh: "短剧", titleJa: "ショート",
  requiredPermission: "content:adult", cardLayout: "landscape", bannerImages: banners("clip", 5),
  sortOptions: SORT_OPTIONS,
  extraFilters: [
    { key: "actor", labelZh: "演员", labelJa: "出演", loadOptions: getClipUsedActors },
  ],
  fetchPage: async (q, page, pageSize) => {
    // 互斥裁决: keyword > tag > actor > 排行
    const p = q.keyword
      ? await searchClip({ keyword: q.keyword, page, pageSize })
      : q.tagId
        ? await listClipByTags({ tagIds: [q.tagId], page, pageSize })
        : q.extra.actor
          ? await listClipByActor({ actor: q.extra.actor, page, pageSize })
          : await rankClip({ order: q.sort as never, page, pageSize });
    return (p.list ?? []).map((c) => card(c.id, c.title, c.actors, c.coverUrl, "clip", c.viewCount, c.favoriteCount,
      { badge: multiEpisodeBadge(c.totalEpisodes, "集") }));
  },
  fetchUsedTags: getClipUsedTags,
  fetchDetail: async (id, tagNames) => {
    const d = await getClipDetail({ id });
    const item = clipDetailToMediaItem(d, tagNames(d.tagIds ?? []));
    item.imageURL = buildCoverUrl(d.clip.coverUrl, "clip");
    return { item, episodeUrls: new Map((d.episodes ?? []).map((e) => [e.num, e.url])) };
  },
  incrementView: (id) => incrementClipView({ id }),
};

// ========== movie 电影 (公开; 元数据最完整的资源) ==========
//
// 与其他资源的两处差异:
//   1. 排序多一档 rating (评分最高) —— 与 anime 同为全量有评分的资源
//   2. 四个筛选维度 (导演/主演/地区/年份), 端点各自独立故 fetchPage 内部裁决互斥优先级
const movieResource: MediaResourceConfig = {
  key: "movie", titleZh: "电影", titleJa: "映画",
  requiredPermission: null, cardLayout: "poster", bannerImages: banners("movie", 5),
  sortOptions: [...SORT_OPTIONS, RATING_SORT],
  extraFilters: [
    { key: "director", labelZh: "导演", labelJa: "監督", loadOptions: getMovieUsedDirectors },
    { key: "actor", labelZh: "主演", labelJa: "出演", loadOptions: getMovieUsedActors },
    { key: "country", labelZh: "地区", labelJa: "地域", loadOptions: getMovieUsedCountries },
    { key: "year", labelZh: "年份", labelJa: "年", loadOptions: getMovieUsedYears },
  ],
  fetchPage: async (q, page, pageSize) => {
    // 互斥裁决: keyword > tag > director > actor > country > year > 排行
    const p = q.keyword
      ? await searchMovie({ keyword: q.keyword, page, pageSize })
      : q.tagId
        ? await listMovieByTags({ tagIds: [q.tagId], page, pageSize })
        : q.extra.director
          ? await listMovieByDirector({ director: q.extra.director, page, pageSize })
          : q.extra.actor
            ? await listMovieByActor({ actor: q.extra.actor, page, pageSize })
            : q.extra.country
              ? await listMovieByCountry({ country: q.extra.country, page, pageSize })
              : q.extra.year
                ? await listMovieByYear({ year: q.extra.year, page, pageSize })
                : await rankMovie({ order: q.sort as never, page, pageSize });
    return (p.list ?? []).map((m) =>
      card(m.id, m.titleCn, m.titleOriginal, m.coverUrl, "movie", m.viewCount, m.favoriteCount,
        { rating: m.rating, badge: runtimeBadge(m.runtime) }));
  },
  fetchUsedTags: getMovieUsedTags,
  fetchDetail: async (id, tagNames) => {
    const d = await getMovieDetail({ id });
    const item = movieDetailToMediaItem(d, tagNames(d.tagIds ?? []));
    return { item, episodeUrls: new Map((d.episodes ?? []).map((e) => [e.num, e.url])) };
  },
  incrementView: (id) => incrementMovieView({ id }),
};

// ========== 导出 ==========

export const mediaResources = {
  anime: animeResource,
  drama: dramaResource,
  av: avResource,
  uraAnime: uraAnimeResource,
  threed: threedResource,
  clip: clipResource,
  movie: movieResource,
} as const;

/** 后端 mediaType 字符串 → 资源配置 key (ura_anime 命名差异在此吸收; album 不在本体系) */
const RESOURCE_BY_MEDIA_TYPE: Partial<Record<MediaType, keyof typeof mediaResources>> = {
  anime: "anime", drama: "drama", av: "av", ura_anime: "uraAnime",
  threed: "threed", clip: "clip", movie: "movie",
};

export type CardLayout = MediaResourceConfig["cardLayout"] | "square";

/**
 * 按后端 mediaType 取卡片布局。
 *
 * 给收藏 / 历史 / 全局搜索这类「一个列表混多种资源」的页面用 —— 它们拿不到单一
 * 资源配置, 此前一律写死 poster, av 封面改横版后在这些页面会被裁成竖条。
 */
export function cardLayoutForMediaType(mediaType: string): CardLayout {
  if (mediaType === "album") return "square";
  const key = RESOURCE_BY_MEDIA_TYPE[mediaType as MediaType];
  return key ? mediaResources[key].cardLayout : "poster";
}
