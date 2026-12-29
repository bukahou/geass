/**
 * 后端明确拒绝的请求 (条件不成立 / 没有这部作品 / 撞名 / 数据库不让写 / 这个账号不能改) 当成一种结果交给页面, 与「没取到」分开:
 * 前者重试也没用, 要把后端说的原因显示出来; 后者仍按失败抛出, 由页面给「重试」。
 * ⭐ 「要先再认证一次」不算拒绝, 原样抛出: 由 useReauth 弹小窗, 认证完接着做。
 */
import { ApiError, needsReauth } from "@/api/core/error";

export interface Refusal {
  refused: "invalid" | "notFound";
  message: string;
}

/** 后端错误码 → 属于哪一种拒绝 */
const REFUSALS: Record<string, Refusal["refused"]> = {
  invalid_argument: "invalid",
  not_found: "notFound",
  failed_precondition: "invalid",
  already_exists: "invalid",
  permission_denied: "invalid",
  account_protected_self: "invalid",
  account_protected_wildcard: "invalid",
  account_protected_manager: "invalid",
};

export const isRefusal = <T extends object>(result: T | Refusal): result is Refusal => "refused" in result;

export async function orRefusal<T extends object>(request: Promise<T>): Promise<T | Refusal> {
  try {
    return await request;
  } catch (e) {
    const refused = e instanceof ApiError && !needsReauth(e) ? REFUSALS[e.code] : undefined;
    if (!refused) throw e;
    return { refused, message: (e as ApiError).message };
  }
}
