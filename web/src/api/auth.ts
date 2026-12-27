/**
 * 登录链路 —— 页面只从这里取, 不直接碰生成代码里的 auth 函数。
 *
 * ⭐ 为什么要这一层: 登录有两处特殊, 放任页面各写一遍一定会漏:
 *   ① 凭据错误 (401) 不该触发 token 刷新 —— request.ts 对 /api/auth/* 的 401 直接以 ApiError 抛出;
 *      成功时仍要验"确实拿到了 token", 防止一个畸形的 200 被当成登录成功。
 *   ② 第三方登录回调拿到 token 时还没写进 store, 取用户必须【显式带头】。
 */
import { logout as logoutApi } from "@/api/v2/generated/auth/auth";
import type { AuthUser } from "@/api/v2/generated/model";
import { apiConfig } from "@/api/core/config";

/**
 * 用【显式传入的 token】取当前用户 (GET /api/v2/me/profile)。
 *
 * ⚠️ 为什么绕开 axios 拦截器: 拦截器从 localStorage 读 token, 而那是 zustand persist
 * 写进去的, 写入【不保证同步】。第三方登录回调正卡在这个时序上 —— 刚从 URL fragment
 * 拿到 token, 还没进 store。先写 store 再请求会踩两个坑:
 *   ① persist 尚未落盘 → 拦截器读不到 token → 401
 *   ② 为了带上 token 提前置 isAuthenticated=true, 而 user 还是空 → 依赖 user 的组件崩
 * ⇒ 这里显式带头, 拿到用户之后再【一次性】写 store。
 */
export async function fetchProfileWithToken(accessToken: string): Promise<AuthUser> {
  const res = await fetch(`${apiConfig.baseURL}/api/v2/me/profile`, {
    headers: { Authorization: `Bearer ${accessToken}` },
  });
  if (!res.ok) {
    // ⛔ 不抛带固定中文文案的 ApiError: toUserMessage 会原样显示它, 日语界面也看到中文。
    //   抛普通 Error ⇒ 调用方回落到本地化的兜底文案; HTTP 状态码只进日志不进界面。
    throw new Error(`获取用户信息失败: HTTP ${res.status}`);
  }
  return (await res.json()) as AuthUser;
}

/**
 * 用 Google 登录的起点。地址里不写上游的名字: 走哪个上游由服务端定, 这个地址不变。
 *
 * ⭐ 用 <a href> 导航而不是 fetch: 要跟着 302 去 Google 转一圈才回来 —— XHR 跟不了这条链, 而且中途要种 cookie。
 */
export function googleLoginURL(next: string): string {
  return `${apiConfig.baseURL}/api/auth/oidc/start?next=${encodeURIComponent(next)}`;
}

/**
 * 登出: 让服务端吊销这一个 refresh token。
 * ⚠️ 失败也不拦着本地登出 —— 用户按了"退出", 本机就必须退出;
 *   服务端那边最坏是这个 refresh 自然过期。
 */
export async function revokeSession(refreshToken: string | null): Promise<void> {
  if (!refreshToken) return;
  try {
    await logoutApi({ refreshToken });
  } catch {
    /* 见上: 不因服务端失败而让用户退不出去 */
  }
}
