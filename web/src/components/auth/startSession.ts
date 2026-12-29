import type { AuthResult } from "@/api/v2/generated/model";
import { useAuthStore } from "@/store/authStore";

/**
 * 回答里带的登录【一次性】写进 store, 之后这个浏览器就是登录着的 (原来登着别的账号也换成它)。
 * @returns false = 回答里没有登录: 事情做成了, 但要自己去登录一次
 */
export function startSession(session: AuthResult | undefined): boolean {
  if (!session?.accessToken || !session.refreshToken || !session.user?.id) return false;
  useAuthStore.getState().login(session.user, session.accessToken, session.refreshToken);
  return true;
}
