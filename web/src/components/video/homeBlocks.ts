/**
 * 首页各块取什么 —— 服务端出网页 (server/homeSnapshot) 与浏览器自己取用的是同一份, 两边不会取成不同的东西。
 * ⭐ 都是公开的、与「我是谁」无关的; 顺序都是后端给的, ⛔ 前端不排、不筛。
 */
import type { AxiosRequestConfig } from "axios";
import {
  getFeatured,
  listAnimeBySeason,
  listAnimeSeasons,
  listMediaTags,
  listRecentByType,
  listReleasedByType,
  queryAnimeV2,
} from "@/api/v2/generated/browse/browse";
import type { FeaturedItem, LibraryOverview, MediaCard, MediaCardPage, MediaType, SeasonRef, TagCount } from "@/api/v2/generated/model";

type Options = AxiosRequestConfig;

/** 题材清单一次取够 (分类页「全部题材」要全部; 首页、各排只取前几个) */
const TAG_LIMIT = 50;

/** 首页的胶囊与图块各取每类作品最多的前几个题材 (清单顺序是后端按作品数排好的) */
export const HOME_CHIPS: [MediaType, number][] = [
  ["anime", 6],
  ["movie", 5],
];
export const HOME_TILES: [MediaType, number][] = [
  ["anime", 5],
  ["movie", 5],
];

export const fetchFeatured = async (options?: Options): Promise<FeaturedItem[]> => (await getFeatured(undefined, options))?.items ?? [];

export const fetchSeasons = async (options?: Options): Promise<SeasonRef[]> => (await listAnimeSeasons(options))?.items ?? [];

/** 有名字的题材 (取不到名字时后端给空串, 跳过) */
export const fetchTags = async (mediaType: MediaType, options?: Options): Promise<TagCount[]> =>
  ((await listMediaTags(mediaType, { limit: TAG_LIMIT }, options))?.items ?? []).filter((x) => x.name);

export const fetchReleased = (mediaType: MediaType, options?: Options): Promise<MediaCardPage> => listReleasedByType(mediaType, { limit: 14 }, options);

export const fetchTopAnime = (options?: Options): Promise<MediaCardPage> => queryAnimeV2({ order: "rating_desc", limit: 10 }, options);

export const fetchDramas = (options?: Options): Promise<MediaCardPage> => listRecentByType("drama", { limit: 5 }, options);

/** 最新的那一季与它的作品 */
export type NewestSeason = SeasonRef & { cards: MediaCard[] };

/** 「哪一季算最新」由季度清单的第一项决定 (后端按季度倒序); 一季都没有时 null */
export async function fetchNewestSeason(options?: Options, seasons: () => Promise<SeasonRef[]> = () => fetchSeasons(options)): Promise<NewestSeason | null> {
  const latest = (await seasons())[0];
  if (!latest) return null;
  const page = await listAnimeBySeason(latest.year, latest.season, { limit: 24 }, options);
  return { ...latest, cards: page?.items ?? [] };
}

/** 网页里带的那几块 */
export interface HomeBlocks {
  /** 主打位, 访客那一份 (登录的人的「今日一影」按人挑, 要自己取) */
  featured: FeaturedItem[];
  /** 各类的前几个题材 (胶囊与图块要的那几个) */
  tags: Partial<Record<MediaType, TagCount[]>>;
  season: NewestSeason | null;
  movies: MediaCardPage;
  topAnime: MediaCardPage;
  dramas: MediaCardPage;
  /** 片库目录, 访客那一份; 各段的预览卡首页不用, 不带 */
  library: LibraryOverview;
}
