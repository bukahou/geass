/**
 * ========================================
 * Drama API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/drama), 底层调 orval 生成函数 (src/api/generated/drama)。
 * 设计同 anime.ts: 页面只依赖本文件, 不直接碰 generated/。契约: api/openapi/gateway.yaml。
 *
 * 端点: listDrama / searchDrama / rankDrama(by: view/favorite/release, 无 rating) /
 *       getDramaById(一次带回 episodes+tagIds) / listDramaEpisodes / getDramaEpisode /
 *       incrementDramaView。过滤维度用 country (无 season/tag)。
 */
export {
  listDrama,
  searchDrama,
  rankDrama,
  getDramaById,
  listDramaEpisodes,
  getDramaEpisode,
  incrementDramaView,
} from "@/api/generated/drama/drama";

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
