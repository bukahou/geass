/**
 * axios 实例 —— 打 geass gateway (与 web/ 同一个 API)。
 *
 * 错误处理沿用 web/ 修过的教训 (PR #37): 不把 axios 的英文技术文案当用户文案,
 * 只展示后端契约里的 message; 5xx 的 traceId 透出给管理员 (管理员正是能用它查链路的人)。
 */
import axios from "axios";
import { clearSession, getToken } from "@/lib/auth";

export const API_BASE =
  process.env.NEXT_PUBLIC_API_BASE ?? "https://geass-api.bukahou.com";

export const http = axios.create({ baseURL: API_BASE, timeout: 20000 });

http.interceptors.request.use((cfg) => {
  const token = getToken();
  if (token) cfg.headers.Authorization = `Bearer ${token}`;
  return cfg;
});

export interface ApiErrorBody {
  code: string;
  message: string;
  traceId?: string;
}

/** 把任意异常转成可展示文案。管理员场景: traceId 直接拼进文案。 */
export function toErrorMessage(e: unknown): string {
  if (axios.isAxiosError(e)) {
    if (e.response?.status === 401) {
      clearSession();
      if (typeof window !== "undefined") window.location.href = "/login/";
      return "登录已过期";
    }
    const body = e.response?.data as ApiErrorBody | undefined;
    if (body?.message) {
      return body.traceId ? `${body.message}（问题编号: ${body.traceId}）` : body.message;
    }
  }
  return "网络错误，请稍后重试";
}
