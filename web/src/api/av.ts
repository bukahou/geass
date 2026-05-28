/**
 * ========================================
 * AV API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/av), 底层调 orval 生成函数 (src/api/generated/av)。
 *
 * 端点: listAv({order|actress|year|tag}) / searchAv({keyword}) / getAvById(id) / incrementAvView(id)。
 * av 为单视频 (AvDetail 含单 url 无 episodes)。
 */
export {
  listAv,
  searchAv,
  getAvById,
  incrementAvView,
} from "@/api/generated/av/av";

export type { Av, AvDetail, AvPage } from "@/api/generated/model";

/**
 * 演员下拉列表 — 后端 av 服务暂无 ListActresses RPC, 先 stub 空。
 * 需要演员筛选下拉时, 给 av 服务加一个 ListActresses RPC + BFF 端点。
 */
export async function getAvActresses(): Promise<string[]> {
  return [];
}
