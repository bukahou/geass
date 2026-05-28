/**
 * ========================================
 * Auth API (geass-go BFF)
 * ========================================
 * login/register/refresh/logout → orval 生成函数 (/api/auth/*, 公开)。
 * 新后端双 token (accessToken + refreshToken); 这里把 AuthUser 映射回前端 User 类型,
 * 让 authStore / LoginModal 等改动最小。
 *
 * 注: getUserInfo/updateUserInfo/updatePassword 是认证端点 (/api/user/*),
 * 后端 BFF 尚未做 (需鉴权中间件), 暂保留旧 service.post (待 user profile BFF 完成后迁)。
 */
import {
  login as loginApi,
  register as registerApi,
  refreshToken as refreshApi,
  logout as logoutApi,
} from "@/api/generated/auth/auth";
import {
  getCurrentUser as getCurrentUserApi,
  updateCurrentUser as updateCurrentUserApi,
  updatePassword as updatePasswordApi,
} from "@/api/generated/user/user";
import type { AuthUser } from "@/api/generated/model";
import type { User } from "@/types/auth";

// 新 BFF AuthUser → 前端 User (字段名对齐: id→userID, avatarUrl→avatar, createdAt→registrationDate)
function toUser(a: AuthUser): User {
  return {
    userID: a.id,
    username: a.username,
    name: a.name || a.username,
    avatar: a.avatarUrl,
    email: a.email,
    emailVerified: a.emailVerified,
    role: a.role,
    registrationDate: a.createdAt as string | undefined,
  };
}

export interface LoginResult {
  user: User;
  accessToken: string;
  refreshToken: string;
}

/** 登录 (失败抛错, 错误消息来自后端) */
export async function login(params: { username: string; password: string }): Promise<LoginResult> {
  const r = (await loginApi({ username: params.username, password: params.password })) as any;
  if (!r?.accessToken) {
    throw new Error(r?.message || "登录失败");
  }
  return { user: toUser(r.user), accessToken: r.accessToken, refreshToken: r.refreshToken };
}

/** 注册 (返回用户; 不自动登录) */
export async function register(params: {
  username: string;
  password: string;
  nickname?: string;
  email?: string;
}): Promise<User> {
  const u = (await registerApi(params)) as any;
  if (!u?.id) {
    throw new Error(u?.message || "注册失败");
  }
  return toUser(u);
}

/** 刷新 access token (用 refreshToken 换新 accessToken) */
export async function refreshToken(refreshTok: string): Promise<{ accessToken: string }> {
  const r = (await refreshApi({ refreshToken: refreshTok })) as any;
  return { accessToken: r?.accessToken ?? "" };
}

/** 登出 (吊销 refreshToken) */
export async function logout(refreshTok: string): Promise<void> {
  await logoutApi({ refreshToken: refreshTok });
}

// ===== 当前用户资料 (需登录; 返回 User, 失败抛错) =====

export async function getUserInfo(): Promise<User> {
  return toUser((await getCurrentUserApi()) as AuthUser);
}

export async function updateUserInfo(params: { name: string; email: string }): Promise<User> {
  return toUser((await updateCurrentUserApi(params)) as AuthUser);
}

export async function updatePassword(params: { oldPassword: string; newPassword: string }): Promise<void> {
  await updatePasswordApi(params);
}
