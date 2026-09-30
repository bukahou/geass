/**
 * 作品页的地址 —— 全站只有一种"打开作品", 差别只在要不要直接播 (iOS `DeskRoute` 同理)。
 *
 * ⚠️ 作品页本身是第四阶段; 在那之前这些链接会落到 404, 这是预期。
 *   ⛔ 不为此做临时占位页 —— 占位与真页面同一个地址, 做了也是要删的东西。
 */
import type { MediaType } from "@/api/v2/generated/model";

export function workHref(mediaType: MediaType, mediaId: number, opts?: { play?: boolean }): string {
  return `/work/${mediaType}/${mediaId}${opts?.play ? "?play=1" : ""}`;
}
