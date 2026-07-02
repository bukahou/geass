/**
 * ========================================
 * Drama API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/drama)。重构 (P3): 底层切到全 POST + body 新端点 (/api/drama/query 等)。
 * 保持旧函数名/签名, 内部改调 queryDrama/getDramaDetailPost/viewDramaPost —— 页面零改动。
 */
import {
  queryDrama,
  getDramaDetailPost,
  viewDramaPost,
  queryDramaUsedCountries,
  listDramaEpisodes,
  getDramaEpisode,
} from "@/api/generated/drama/drama";
import type {
  DramaDetail,
  DramaPage,
  ListDramaParams,
  RankDramaParams,
  SearchDramaParams,
} from "@/api/generated/model";

export { RankDramaBy } from "@/api/generated/model";
export type {
  Drama,
  DramaDetail,
  DramaPage,
  DramaEpisode,
  ListDramaParams,
  RankDramaParams,
  SearchDramaParams,
} from "@/api/generated/model";

export function listDrama(params?: ListDramaParams): Promise<DramaPage> {
  return queryDrama({
    page: params?.page,
    pageSize: params?.pageSize,
    type: params?.type,
    country: params?.country,
    year: params?.year,
    tagIds: params?.tag ? params.tag.split(",").map((s) => Number(s.trim())).filter((n) => !Number.isNaN(n)) : undefined,
  });
}

export function searchDrama(params: SearchDramaParams): Promise<DramaPage> {
  return queryDrama({ keyword: params.keyword, page: params.page, pageSize: params.pageSize });
}

export function rankDrama(params: RankDramaParams): Promise<DramaPage> {
  return queryDrama({ order: params.by as any, page: params.page, pageSize: params.pageSize });
}

export function getDramaById(id: number): Promise<DramaDetail> {
  return getDramaDetailPost({ id });
}

export function incrementDramaView(id: number) {
  return viewDramaPost({ id });
}

/** 在用地区 (去重) — POST /api/drama/used-countries。 */
export async function listDramaUsedCountries(): Promise<string[]> {
  return (await queryDramaUsedCountries()) ?? [];
}

export { listDramaEpisodes, getDramaEpisode };

// 可组合查询直通 (config 层组合筛选用)
export { queryDrama } from "@/api/generated/drama/drama";
export type { DramaQueryInput } from "@/api/generated/model";
export { queryDramaUsedYears } from "@/api/generated/drama/drama";
