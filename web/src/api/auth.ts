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
  sendRegisterCode as sendRegisterCodeApi,
  forgotPassword as forgotPasswordApi,
  resetPassword as resetPasswordApi,
  refreshToken as refreshApi,
  logout as logoutApi,
} from "@/api/generated/auth/auth";
import {
  getCurrentUserPost as getCurrentUserApi,
  updateCurrentUser as updateCurrentUserApi,
  updatePassword as updatePasswordApi,
} from "@/api/generated/user/user";
import type {AuthUser} from "@/api/generated/model";
import type { User } from "@/types/auth";
import { apiConfig } from "@/api/core/config";
import { ApiError, isApiErrorBody } from "@/api/core/error";

// 新 BFF AuthUser → 前端 User (字段名对齐: id→userID, avatarUrl→avatar, createdAt→registrationDate)
function toUser(a: AuthUser): User {
  return {
    userID: a.id,
    username: a.username,
    name: a.name || a.username,
    avatar: a.avatarUrl,
    email: a.email,
    emailVerified: a.emailVerified,
    permissions: a.permissions ?? [],
    registrationDate: a.createdAt as string | undefined,
  };
}

/**
 * 用【显式传入的 token】取用户信息。
 *
 * 与 getUserInfo() 的区别: 后者依赖 axios 拦截器从 localStorage 里读 token,
 * 而拦截器读的是 zustand persist 写进去的值 —— 那个写入不保证同步。
 *
 * 第三方登录的回调页正好卡在这个时序上: 它刚从 URL fragment 拿到 token,
 * 还没写进 store。先写 store 再请求会踩两个坑:
 *
 *   ① persist 尚未落盘 → 拦截器读不到 token → 401
 *   ② 为了让请求带上 token 而提前置 isAuthenticated=true, 但此时 user 还是空 →
 *      依赖 user 的组件 (TopBar 等) 立刻渲染并崩掉
 *
 * 所以这里绕开拦截器: 显式带头、拿到用户之后再【一次性】写 store。
 */
export async function getUserInfoWithToken(accessToken: string): Promise<User> {
  const res = await fetch(`${apiConfig.baseURL}/api/user/info`, {
    method: "POST",
    headers: { Authorization: `Bearer ${accessToken}` },
  });
  if (!res.ok) {
    // HTTP 状态码不进用户可见文案 —— 这是个裸 fetch, 不经过 axios 拦截器,
    // 所以要在这里自己守住"不把技术细节当文案"这条线。
    throw new ApiError({ code: "internal", message: "获取用户信息失败" });
  }
  return toUser((await res.json()) as AuthUser);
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
    // 用 ApiError 而非裸 Error: 保住 code 与 traceId, 让上层能区分
    // "凭据错误"和"服务端故障", 后者要把 traceId 展示给用户 (见 api/core/error.ts)。
    throw isApiErrorBody(r) ? new ApiError(r) : new ApiError({ code: "internal", message: "登录失败" });
  }
  return { user: toUser(r.user), accessToken: r.accessToken, refreshToken: r.refreshToken };
}

/** 发注册验证码 (fail-fast 查 username+email 重复后发码到邮箱; 失败抛错) */
export async function sendRegisterCode(params: { username: string; email: string }): Promise<void> {
  await sendRegisterCodeApi(params);
}

/** 注册 (校验邮箱验证码; 返回用户; 不自动登录) */
export async function register(params: {
  username: string;
  password: string;
  email: string;
  code: string;
  nickname?: string;
}): Promise<User> {
  const u = (await registerApi(params)) as any;
  if (!u?.id) {
    throw isApiErrorBody(u) ? new ApiError(u) : new ApiError({ code: "internal", message: "注册失败" });
  }
  return toUser(u);
}

/** 发重置密码验证码 (防枚举: 邮箱不存在也成功返回, 不抛错) */
export async function forgotPassword(params: { email: string }): Promise<void> {
  await forgotPasswordApi(params);
}

/** 凭验证码重置密码 (成功后所有 session 失效; 失败抛错) */
export async function resetPassword(params: {
  email: string;
  code: string;
  newPassword: string;
}): Promise<void> {
  await resetPasswordApi(params);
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
