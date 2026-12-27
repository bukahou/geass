/**
 * 离开网站去第三方那边再认证一次, 再回到登录的回调页: 出发时记下是谁、要回到哪, 回来时取一次。
 *
 * ⭐ 回来的是同一个人才接着做原来的事; 在那边选了另一个账号的当成换账号, 不接着做。
 * ⭐ 只放在这个标签页的 sessionStorage 里, 取过就没了。⛔ 不放填到一半的内容。
 */
import { useAuthStore } from "@/store/authStore";

const KEY = "geass-reauth";

export interface ReauthTrip {
  userId: string;
  next: string;
}

export function leaveForReauth(next: string) {
  const userId = useAuthStore.getState().user?.id;
  if (!userId) return;
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ userId, next } satisfies ReauthTrip));
  } catch {
    // 存不下: 回来时照普通登录处理
  }
}

/** 取一次, 取完就清掉; 不是去再认证的返回 null */
export function takeReauthTrip(): ReauthTrip | null {
  try {
    const trip = JSON.parse(sessionStorage.getItem(KEY) ?? "null") as Partial<ReauthTrip> | null;
    sessionStorage.removeItem(KEY);
    return trip?.userId && trip.next ? { userId: trip.userId, next: trip.next } : null;
  } catch {
    return null;
  }
}

/** 登录好之后去哪。换了一个人的不接着做原来那件事, 去首页 */
export const nextAfterTrip = (trip: ReauthTrip | null, signedIn: string, next: string): string => (trip && trip.userId !== signedIn ? "/" : next);
