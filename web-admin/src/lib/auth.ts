/**
 * 认证状态 —— localStorage 持有 token + 用户快照。
 *
 * 这里的 role>=3 检查是【软门禁】(避免非管理员看到一个全是报错的壳),
 * 真正的门禁在 gateway: RESTAdminPrefixes (端点级) + admin 服务 requireAdmin (纵深)。
 * 改这里的判断不会多拿到任何数据。
 */
const TOKEN_KEY = "geass_admin_token";
const USER_KEY = "geass_admin_user";

export interface AdminUser {
  id: number;
  username: string;
  role: number;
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
  return !!getToken() && !!u && u.role >= 3;
}
