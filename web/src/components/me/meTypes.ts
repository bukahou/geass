/**
 * "我的"各页的类型筛选 —— 每个接口接受的类型不同, ⛔ 不给出"点了必定 400"的选项。
 *
 * ⚠️ 这是后端各服务白名单的镜像 (history / favorite: validMediaTypes; library: 在追):
 *   - 观看历史 / 收藏: anime drama movie + av uraanime threed clip voice (⛔ 无 album / song)
 *   - 在追:            anime drama + threed clip (音声每集是独立的一部, 不可追)
 *   后端加类型时这里要跟着改 —— 规范检查已记录"类型白名单多份"的问题, 根治是后端在契约里下发枚举。
 * ⭐ 公开与私密分开 (用户 2026-10-11 裁定): 「我的」各页只给 base (公开类型), 后端不传 domain 即只有公开;
 *   私密区的「我的私密」(/private/me/*) 只给 adult, 请求带 domain=private。⛔ 公开页上不给私密类型的筛选项。
 */
import type { MediaType } from "@/api/v2/generated/model";

export interface MeTypeSet {
  /** 公开领域 (「我的」) 的筛选项 */
  base: MediaType[];
  /** 私密领域 (「我的私密」, 需 content:adult) 的筛选项 */
  adult: MediaType[];
}

export const HISTORY_TYPES: MeTypeSet = { base: ["anime", "drama", "movie"], adult: ["av", "uraanime", "threed", "clip", "voice"] };
export const FAVORITE_TYPES: MeTypeSet = HISTORY_TYPES;
export const FOLLOW_TYPES: MeTypeSet = { base: ["anime", "drama"], adult: ["threed", "clip"] };
