/**
 * ========================================
 * Anime API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/anime), 底层调 orval 从契约生成的函数 (src/api/generated/anime)。
 *
 * 设计 (薄业务封装层): 页面/组件只依赖本文件, 不直接 import generated/ ——
 * 隔离 codegen 改名/路径波及。契约源头: api/openapi/gateway.yaml → `npm run gen:api`。
 *
 * 端点 (全 GET, 写操作 POST):
 *   listAnime(params)        GET  /api/anime              按 query 分发 (type/season/year/tag)
 *   searchAnime(params)      GET  /api/anime/search       关键词搜索
 *   rankAnime(params)        GET  /api/anime/ranking      排行 (by: view/favorite/release/rating)
 *   getAnimeById(id)         GET  /api/anime/{id}         详情 (一次带回 episodes + tagIds)
 *   listAnimeEpisodes(id)    GET  /api/anime/{id}/episodes
 *   getAnimeEpisode(id, num) GET  /api/anime/{id}/episodes/{num}
 *   incrementAnimeView(id)   POST /api/anime/{id}/view    观看 +1
 */
export {
  listAnime,
  searchAnime,
  rankAnime,
  getAnimeById,
  listAnimeEpisodes,
  getAnimeEpisode,
  incrementAnimeView,
} from "@/api/generated/anime/anime";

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
