/**
 * ========================================
 * UraAnime API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/ura-anime)。重构 (P3): 底层切到全 POST + body 新端点。
 * 保持旧函数名/签名, 内部改调 queryUraAnime/getUraAnimeDetailPost/viewUraAnimePost。
 */
import {
  queryUraAnime,
  getUraAnimeDetailPost,
  viewUraAnimePost,
  queryUraAnimeUsedYears,
  queryUraAnimeUsedSeries,
} from "@/api/generated/uraanime/uraanime";
import type { UraAnimeDetail, UraAnimePage, ListUraAnimeParams } from "@/api/generated/model";

export type { UraAnime, UraAnimeDetail, UraAnimePage } from "@/api/generated/model";

export function listUraAnime(params?: ListUraAnimeParams): Promise<UraAnimePage> {
  return queryUraAnime({
    page: params?.page,
    pageSize: params?.pageSize,
    year: params?.year,
    order: params?.order as any,
    tagIds: params?.tag ? params.tag.split(",").map((s) => Number(s.trim())).filter((n) => !Number.isNaN(n)) : undefined,
  });
}

export function searchUraAnime(params: { keyword: string; page?: number; pageSize?: number }): Promise<UraAnimePage> {
  return queryUraAnime({ keyword: params.keyword, page: params.page, pageSize: params.pageSize });
}

export function getUraAnimeById(id: number): Promise<UraAnimeDetail> {
  return getUraAnimeDetailPost({ id });
}

export function incrementUraAnimeView(id: number) {
  return viewUraAnimePost({ id });
}

/** 年份下拉 (在用, 去重) — 重构后接上后端 POST /api/uraanime/used-years。 */
export async function getUraAnimeReleaseYears(): Promise<string[]> {
  return (await queryUraAnimeUsedYears()) ?? [];
}

/** 系列下拉 (在用, 去重) — 重构后接上后端 POST /api/uraanime/used-series。 */
export async function getUraAnimeSeries(): Promise<string[]> {
  return (await queryUraAnimeUsedSeries()) ?? [];
}

// 可组合查询直通 (config 层组合筛选用)
export { queryUraAnime } from "@/api/generated/uraanime/uraanime";
export type { UraAnimeQueryInput } from "@/api/generated/model";
