/**
 * 首页的网页里带哪几块, 各取多少 (带法见 publicSnapshot)。
 * ⭐ 只带与「我是谁」无关、不随机的: 音乐一段每次打开都随机, 不带。
 */
import { getLibraryOverview } from "@/api/v2/generated/browse/browse";
import type { Snapshot } from "@/components/desk";
import {
  HOME_CHIPS,
  HOME_TILES,
  fetchDramas,
  fetchFeatured,
  fetchNewestSeason,
  fetchReleased,
  fetchTags,
  fetchTopAnime,
  type HomeBlocks,
} from "@/components/video/homeBlocks";
import { takeSnapshot, type Loaders } from "./publicSnapshot";

const TAG_TYPES = HOME_CHIPS.map(([mediaType]) => mediaType);
const TAGS_SHOWN = Math.max(...[...HOME_CHIPS, ...HOME_TILES].map(([, n]) => n));

const loaders: Loaders<HomeBlocks> = {
  featured: fetchFeatured,
  tags: async (options) => {
    const lists = await Promise.all(TAG_TYPES.map((mt) => fetchTags(mt, options)));
    return Object.fromEntries(TAG_TYPES.map((mt, i) => [mt, lists[i].slice(0, TAGS_SHOWN)]));
  },
  season: (options) => fetchNewestSeason(options),
  movies: (options) => fetchReleased("movie", options),
  topAnime: fetchTopAnime,
  dramas: fetchDramas,
  library: async (options) => {
    const overview = await getLibraryOverview(options);
    return { ...overview, sections: overview.sections.map((section) => ({ ...section, recentCards: undefined })) };
  },
};

export const takeHomeSnapshot = (): Promise<Snapshot<HomeBlocks> | null> => takeSnapshot("首页", loaders);
