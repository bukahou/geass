/**
 * "我的"各页的类型筛选 —— 每个接口接受的类型不同, ⛔ 不给出"点了必定 400"的选项。
 *
 * ⚠️ 这是后端各服务白名单的镜像 (history / favorite: validMediaTypes; library: 在追):
 *   - 观看历史 / 收藏: anime drama movie + av uraanime threed clip (⛔ 无 album / voice)
 *   - 在追:            anime drama + threed clip
 *   后端加类型时这里要跟着改 —— 规范检查已记录"类型白名单多份"的问题, 根治是后端在契约里下发枚举。
 * ⭐ 私密类型只对有 content:adult 的人给出; 历史的"全部"本就不含私密内容 (后端设计: 显式点名才返回)。
 */
import type { MediaType } from "@/api/v2/generated/model";

export interface MeTypeSet {
  base: MediaType[];
  /** 需要 content:adult 才给出的 */
  adult: MediaType[];
}

export const HISTORY_TYPES: MeTypeSet = { base: ["anime", "drama", "movie"], adult: ["av", "uraanime", "threed", "clip"] };
export const FAVORITE_TYPES: MeTypeSet = HISTORY_TYPES;
export const FOLLOW_TYPES: MeTypeSet = { base: ["anime", "drama"], adult: ["threed", "clip"] };
