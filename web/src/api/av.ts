/**
 * ========================================
 * AV API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/av), 底层调 orval 生成函数 (src/api/generated/av)。
 *
 * 端点: listAv({order|actress|year|tag}) / searchAv({keyword}) / getAvById(id) / incrementAvView(id)。
 * av 为单视频 (AvDetail 含单 url 无 episodes)。
 */
import { listAvActresses } from "@/api/generated/av/av";

export {
  listAv,
  searchAv,
  getAvById,
  incrementAvView,
} from "@/api/generated/av/av";

export type { Av, AvDetail, AvPage } from "@/api/generated/model";

/** 演员下拉列表 — 走网关 /api/av/actresses (av 主表 DISTINCT actress, 去重)。 */
export async function getAvActresses(): Promise<string[]> {
  return (await listAvActresses()) ?? [];
}
