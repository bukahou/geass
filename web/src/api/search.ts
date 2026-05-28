/**
 * ========================================
 * Search API (geass_v2)
 * ========================================
 * Unified search across multiple media types
 */
import { searchAnime } from "./anime";
import { searchAv } from "./av";
import { searchUraAnime } from "./ura-anime";
import type { SearchRequest } from "@/types/common";
// anime 已迁到新 BFF, 用生成类型; av/ura 未迁, 仍用旧类型 (节奏1 逐资源隔离)
import type { Anime } from "@/api/anime";
import type { Av } from "@/api/av"; // 已迁新 BFF
import type { UraAnime } from "@/api/ura-anime"; // 已迁新 BFF

// ========== Types ==========

export interface SearchResults {
  anime: Anime[];
  av: Av[];
  uraAnime: UraAnime[];
}

export interface SearchResultCounts {
  anime: number;
  av: number;
  uraAnime: number;
  total: number;
}

export interface UnifiedSearchResponse {
  results: SearchResults;
  counts: SearchResultCounts;
  keyword: string;
}

// ========== API Functions ==========

/**
 * Search public content (anime only)
 * No authentication required
 */
export async function searchPublic(
  keyword: string,
  page = 1,
  pageSize = 10
): Promise<{ anime: Anime[]; counts: { anime: number } }> {
  const [animeRes] = await Promise.allSettled([
    searchAnime({ keyword, page, pageSize }),
  ]);

  // PageResponse returns list directly, not wrapped in BaseResponse
  const anime =
    animeRes.status === "fulfilled" && animeRes.value?.list
      ? animeRes.value.list
      : [];

  return {
    anime,
    counts: {
      anime: animeRes.status === "fulfilled" ? animeRes.value?.total || 0 : 0,
    },
  };
}

/**
 * Search adult content (av + ura-anime)
 * Requires authentication (role >= 2)
 */
export async function searchAdult(
  keyword: string,
  page = 1,
  pageSize = 10
): Promise<{ av: Av[]; uraAnime: UraAnime[]; counts: { av: number; uraAnime: number } }> {
  const searchParams: SearchRequest = {
    page,
    pageSize,
    query: { keyword },
  };

  const [avRes, uraAnimeRes] = await Promise.allSettled([
    searchAv({ keyword, page, pageSize }), // 新 BFF 签名
    searchUraAnime({ keyword, page, pageSize }), // 新 BFF 签名
  ]);

  // PageResponse returns list directly, not wrapped in BaseResponse
  const av =
    avRes.status === "fulfilled" && avRes.value?.list
      ? avRes.value.list
      : [];

  const uraAnime =
    uraAnimeRes.status === "fulfilled" && uraAnimeRes.value?.list
      ? uraAnimeRes.value.list
      : [];

  return {
    av,
    uraAnime,
    counts: {
      av: avRes.status === "fulfilled" ? avRes.value?.total || 0 : 0,
      uraAnime: uraAnimeRes.status === "fulfilled" ? uraAnimeRes.value?.total || 0 : 0,
    },
  };
}

/**
 * Unified search across all media types
 * Automatically includes adult content if user has access (role >= 2)
 */
export async function searchAll(
  keyword: string,
  hasAdultAccess: boolean,
  page = 1,
  pageSize = 10
): Promise<UnifiedSearchResponse> {
  // Always search public content (anime only)
  const publicResults = await searchPublic(keyword, page, pageSize);

  // Search adult content if user has access (role >= 2)
  let adultResults = { av: [] as Av[], uraAnime: [] as UraAnime[], counts: { av: 0, uraAnime: 0 } };
  if (hasAdultAccess) {
    try {
      adultResults = await searchAdult(keyword, page, pageSize);
    } catch (error) {
      // User might not have permission, ignore error
      console.warn("Adult search failed:", error);
    }
  }

  const counts: SearchResultCounts = {
    anime: publicResults.counts.anime,
    av: adultResults.counts.av,
    uraAnime: adultResults.counts.uraAnime,
    total:
      publicResults.counts.anime +
      adultResults.counts.av +
      adultResults.counts.uraAnime,
  };

  return {
    results: {
      anime: publicResults.anime,
      av: adultResults.av,
      uraAnime: adultResults.uraAnime,
    },
    counts,
    keyword,
  };
}
