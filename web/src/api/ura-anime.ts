/**
 * ========================================
 * UraAnime API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/ura-anime), 底层调 orval 生成函数 (src/api/generated/uraanime)。
 *
 * 端点: listUraAnime({order|year|tag}) / searchUraAnime({keyword}) /
 *       getUraAnimeById(id) / incrementUraAnimeView(id)。里番为单视频 (含单 url 无 episodes)。
 */
export {
  listUraAnime,
  searchUraAnime,
  getUraAnimeById,
  incrementUraAnimeView,
} from "@/api/generated/uraanime/uraanime";

export type { UraAnime, UraAnimeDetail, UraAnimePage } from "@/api/generated/model";

/**
 * 年份下拉列表 — 后端暂无 ListReleaseYears RPC, 先 stub 空。
 * 需要年份下拉时, 给 uraanime 服务加一个 RPC + BFF 端点。
 */
export async function getUraAnimeReleaseYears(): Promise<string[]> {
  return [];
}

/**
 * 系列下拉列表 — 后端暂无 ListSeries RPC, 先 stub 空。
 */
export async function getUraAnimeSeries(): Promise<string[]> {
  return [];
}
