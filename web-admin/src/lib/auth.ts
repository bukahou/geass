/**
 * 认证状态 —— localStorage 持有 token + 用户快照。
 *
 * 这里的权限检查是【软门禁】(避免非管理员看到一个全是报错的壳),
 * 真正的门禁在 gateway (端点级) + admin 服务 requireAdmin (纵深)。
 * 改这里的判断不会多拿到任何数据。
 *
 * ⚠️ 2026-09-05: role 数字换成权限字符串数组。
 * ⛔ 只精确匹配与单个 `*`, 不做部分通配 —— 与后端同一规则。
 * 前端做部分通配会让"界面显示能点、点了 403"这类不一致悄悄出现。
 */
const TOKEN_KEY = "geass_admin_token";
const USER_KEY = "geass_admin_user";

export interface AdminUser {
  /** UUID 字符串形式 */
  id: string;
  username: string;
  /**
   * 权限集。⭐ 空数组是【正常状态】(普通用户),
   * ⛔ 不得解释成"还没加载" —— 那会让一个无权限用户看起来像加载中。
   */
  permissions: string[];
}

/** 人员管理权限 —— 与后端 model.PermUserManage 一致。 */
export const PERM_USER_MANAGE = "user:manage";
/** 超级管理员。 */
export const PERM_ALL = "*";

/**
 * hasPermission 判断权限。
 *
 * ⛔ 只精确匹配与单个 `*`。不做 `user:*` 这类部分通配 ——
 * 匹配器要正确处理分隔符边界、空段、转义, 每个疏漏都是一次判断错误;
 * 而前端判断错的表现是"按钮能点但后端 403", 比直接不显示更让人困惑。
 */
export function hasPermission(user: AdminUser | null, perm: string): boolean {
  if (!user?.permissions) return false;
  return user.permissions.includes(PERM_ALL) || user.permissions.includes(perm);
}

export function saveSession(token: string, user: AdminUser): void {
  localStorage.setItem(TOKEN_KEY, token);
  localStorage.setItem(USER_KEY, JSON.stringify(user));
}

export function clearSession(): void {
  localStorage.removeItem(TOKEN_KEY);
  localStorage.removeItem(USER_KEY);
}

export function getToken(): string | null {
  return typeof window === "undefined" ? null : localStorage.getItem(TOKEN_KEY);
}

export function getUser(): AdminUser | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = localStorage.getItem(USER_KEY);
    return raw ? (JSON.parse(raw) as AdminUser) : null;
  } catch {
    return null;
  }
}

export function isAdminSession(): boolean {
  const u = getUser();
  return !!getToken() && hasPermission(u, PERM_USER_MANAGE);
}
