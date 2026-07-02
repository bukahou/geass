/**
 * ========================================
 * Search API — 跨资源统一搜索
 * ========================================
 * 公开: anime + drama; 成人 (role>=2): av + uraAnime + threed + clip。
 * 各资源并发 Promise.allSettled, 单资源失败不影响其他。
 */
import { searchAnime, type Anime } from "./anime";
import { searchDrama, type Drama } from "./drama";
import { searchAv, type Av } from "./av";
import { searchUraAnime, type UraAnime } from "./ura-anime";
import { searchThreed, type Threed } from "./threed";
import { searchClip, type Clip } from "./clip";

// ========== Types ==========

export interface SearchResults {
  anime: Anime[];
  drama: Drama[];
  av: Av[];
  uraAnime: UraAnime[];
  threed: Threed[];
  clip: Clip[];
}

export interface SearchResultCounts {
  anime: number;
  drama: number;
  av: number;
  uraAnime: number;
  threed: number;
  clip: number;
  total: number;
}

export interface UnifiedSearchResponse {
  results: SearchResults;
  counts: SearchResultCounts;
  keyword: string;
}

// ========== 内部工具 ==========

interface PageLike<T> {
  list?: T[];
  total?: number;
}

function unwrap<T>(res: PromiseSettledResult<PageLike<T>>): { list: T[]; total: number } {
  if (res.status === "fulfilled" && res.value?.list) {
    return { list: res.value.list, total: res.value.total ?? 0 };
  }
  return { list: [], total: 0 };
}

// ========== API Functions ==========

/** 公开资源搜索 (anime + drama), 无需登录 */
export async function searchPublic(keyword: string, page = 1, pageSize = 10) {
  const [animeRes, dramaRes] = await Promise.allSettled([
    searchAnime({ keyword, page, pageSize }),
    searchDrama({ keyword, page, pageSize }),
  ]);
  return { anime: unwrap(animeRes), drama: unwrap(dramaRes) };
}

/** 成人资源搜索 (av + uraAnime + threed + clip), 需 role>=2 */
export async function searchAdult(keyword: string, page = 1, pageSize = 10) {
  const [avRes, uraRes, threedRes, clipRes] = await Promise.allSettled([
    searchAv({ keyword, page, pageSize }),
    searchUraAnime({ keyword, page, pageSize }),
    searchThreed({ keyword, page, pageSize }),
    searchClip({ keyword, page, pageSize }),
  ]);
  return {
    av: unwrap(avRes),
    uraAnime: unwrap(uraRes),
    threed: unwrap(threedRes),
    clip: unwrap(clipRes),
  };
}

/** 全站统一搜索: 公开必搜, 成人按权限附加 */
export async function searchAll(
  keyword: string,
  hasAdultAccess: boolean,
  page = 1,
  pageSize = 10
): Promise<UnifiedSearchResponse> {
  const empty = { list: [], total: 0 };
  const [pub, adult] = await Promise.all([
    searchPublic(keyword, page, pageSize),
    hasAdultAccess
      ? searchAdult(keyword, page, pageSize)
      : Promise.resolve({ av: empty, uraAnime: empty, threed: empty, clip: empty }),
  ]);

  const counts: SearchResultCounts = {
    anime: pub.anime.total,
    drama: pub.drama.total,
    av: adult.av.total,
    uraAnime: adult.uraAnime.total,
    threed: adult.threed.total,
    clip: adult.clip.total,
    total:
      pub.anime.total + pub.drama.total + adult.av.total +
      adult.uraAnime.total + adult.threed.total + adult.clip.total,
  };

  return {
    results: {
      anime: pub.anime.list as Anime[],
      drama: pub.drama.list as Drama[],
      av: adult.av.list as Av[],
      uraAnime: adult.uraAnime.list as UraAnime[],
      threed: adult.threed.list as Threed[],
      clip: adult.clip.list as Clip[],
    },
    counts,
    keyword,
  };
}
