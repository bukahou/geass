/**
 * axios 实例 —— 打 geass gateway (与 web/ 同一个 API)。
 *
 * 错误处理沿用 web/ 修过的教训 (PR #37): 不把 axios 的英文技术文案当用户文案,
 * 只展示后端契约里的 message; 5xx 的 traceId 透出给管理员 (管理员正是能用它查链路的人)。
 */
import axios, { type AxiosRequestConfig } from "axios";
import { clearSession, getToken } from "@/lib/auth";

// ⛔ 不给默认值: 缺了 next.config.ts 会让构建失败 (默认值会让本地开发悄悄打到生产接口)。
export const API_BASE = process.env.NEXT_PUBLIC_API_BASE as string;

export const http = axios.create({ baseURL: API_BASE, timeout: 20000 });

http.interceptors.request.use((cfg) => {
  const token = getToken();
  if (token) cfg.headers.Authorization = `Bearer ${token}`;
  return cfg;
});

/** 登录请求本身。它的 401 是凭据错误 (用户名或密码不对), 不是会话失效。 */
const LOGIN_PATH = "/api/auth/login";

function isLoginRequest(cfg: { url?: string } | undefined): boolean {
  return cfg?.url === LOGIN_PATH;
}

// 401 只在这里处理一次: 已登录请求的 401 = 会话失效 → 清登录态回登录页。
// ⛔ 登录请求的 401 原样交给登录页显示后端文案 —— 在这里跳转会整页刷新, 错误提示随之消失。
http.interceptors.response.use(
  (res) => res,
  (error) => {
    if (axios.isAxiosError(error) && error.response?.status === 401 && !isLoginRequest(error.config)) {
      clearSession();
      if (typeof window !== "undefined") window.location.href = "/login";
    }
    return Promise.reject(error);
  },
);

export interface ApiErrorBody {
  code: string;
  message: string;
  traceId?: string;
}

/** 把任意异常转成可展示文案。管理员场景: traceId 直接拼进文案。 */
export function toErrorMessage(e: unknown): string {
  if (axios.isAxiosError(e)) {
    // 跳转已由响应拦截器做了; 这里只给文案 (登录请求的 401 落到下面, 显示后端给的原因)
    if (e.response?.status === 401 && !isLoginRequest(e.config)) {
      return "登录已过期";
    }
    const body = e.response?.data as ApiErrorBody | undefined;
    if (body?.message) {
      return body.traceId ? `${body.message}（问题编号: ${body.traceId}）` : body.message;
    }
  }
  return "网络错误，请稍后重试";
}

/** orval 生成函数的底层请求: 走同一个 http 实例 (token 注入与 401 处理只在上面一处), 返回响应体。 */
export const orvalMutator = <T>(config: AxiosRequestConfig, options?: AxiosRequestConfig): Promise<T> =>
  http.request<T>({ ...config, ...options }).then((r) => r.data);
