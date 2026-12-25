/**
 * 本机按账号记着的东西 (登录态本身不在这里, 见 authStorageKey): 退出登录、登录过期时一起清掉。
 * ⚠️ 新加一样按账号记的, 键写在这里并放进 ACCOUNT_KEYS, 否则退出之后还留在这台机器上。
 */

/** 今天那一份首页主打位 (见 components/video/rememberedFeatured) */
export const FEATURED_TODAY_KEY = "geass-featured-today";

const ACCOUNT_KEYS = [FEATURED_TODAY_KEY];

export function clearAccountStorage() {
  if (typeof window === "undefined") return;
  try {
    ACCOUNT_KEYS.forEach((key) => localStorage.removeItem(key));
  } catch {
    // 存储被禁用: 本来就没存下什么
  }
}
