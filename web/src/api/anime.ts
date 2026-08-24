/**
 * ========================================
 * Anime API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/anime)。页面只依赖本文件的函数名/签名。
 *
 * 重构 (P3): 底层已切到全 POST + body 的新端点 (/api/anime/query 等)。
 * 本文件保持旧函数名/签名不变 (listAnime/searchAnime/rankAnime/getAnimeById/...),
 * 内部改调新 queryAnime/getAnimeDetailPost/viewAnimePost —— 页面零改动。
 * 单维度筛选时 body 只传一个字段; 组合筛选 UI 以后再加 (后端已支持任意组合 AND)。
 */
import {
  queryAnime,
  getAnimeDetailPost,
  viewAnimePost,
} from "@/api/generated/anime/anime";
import type {
  AnimeDetail,
  AnimePage,
  ListAnimeParams,
  RankAnimeParams,
  SearchAnimeParams,
} from "@/api/generated/model";

export { RankAnimeBy } from "@/api/generated/model";
export type {
  Anime,
  AnimeDetail,
  AnimePage,
  EpisodeView,
  ListAnimeParams,
  RankAnimeParams,
  SearchAnimeParams,
} from "@/api/generated/model";

// listAnime: 旧"按 query 分发"→ 新 /query (单维度时 body 只传一个字段)。
export function listAnime(params?: ListAnimeParams): Promise<AnimePage> {
  return queryAnime({
    page: params?.page,
    pageSize: params?.pageSize,
    type: params?.type,
    studio: params?.studio,
    season: params?.season,
    year: params?.year,
    // 旧 tag 是逗号串 "1,2", 新契约要 tagIds 数组
    tagIds: params?.tag ? params.tag.split(",").map((s) => Number(s.trim())).filter((n) => !Number.isNaN(n)) : undefined,
  });
}

export function searchAnime(params: SearchAnimeParams): Promise<AnimePage> {
  return queryAnime({ keyword: params.keyword, page: params.page, pageSize: params.pageSize });
}

export function rankAnime(params: RankAnimeParams): Promise<AnimePage> {
  return queryAnime({ order: params.by as any, page: params.page, pageSize: params.pageSize });
}

export function getAnimeById(id: number): Promise<AnimeDetail> {
  return getAnimeDetailPost({ id });
}

export function incrementAnimeView(id: number) {
  return viewAnimePost({ id });
}

// 集相关暂保留 (详情已含 episodes; 这两个旧接口仍可用)。
// 分集列表/单集不再单独暴露: 详情端点 (/api/anime/detail) 已随 AnimeDetail 返回全部集,
// 原先那两个 re-export 走的是 /api-old, 且无任何应用层调用者。

// 可组合查询直通 (config 层组合筛选用: keyword+tagIds+year+order 任意 AND)
export { queryAnime } from "@/api/generated/anime/anime";
export type { AnimeQueryInput } from "@/api/generated/model";
export { queryAnimeUsedYears } from "@/api/generated/anime/anime";
