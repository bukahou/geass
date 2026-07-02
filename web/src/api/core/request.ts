/**
 * ========================================
 * HTTP Request Client
 * ========================================
 */
import axios, { AxiosInstance, AxiosResponse, AxiosRequestConfig } from "axios";
import { apiConfig } from "./config";

/**
 * Custom Axios instance type
 * Returns Promise<T> instead of Promise<AxiosResponse<T>>
 */
interface CustomAxiosInstance {
  post<T = unknown>(url: string, data?: unknown): Promise<T>;
  get<T = unknown>(url: string): Promise<T>;
}

/**
 * Create base Axios instance
 */
const axiosInstance: AxiosInstance = axios.create({
  baseURL: apiConfig.baseURL,
  timeout: apiConfig.timeout,
});

/**
 * Get token from Zustand persisted storage
 */
function getStoredToken(): string | null {
  if (typeof window === "undefined") return null;

  try {
    const stored = localStorage.getItem("geass-auth");
    if (!stored) return null;

    const parsed = JSON.parse(stored);
    return parsed?.state?.token || null;
  } catch {
    return null;
  }
}

/**
 * Update token in Zustand persisted storage
 */
function updateStoredToken(newToken: string) {
  if (typeof window === "undefined") return;

  try {
    const stored = localStorage.getItem("geass-auth");
    if (!stored) return;

    const parsed = JSON.parse(stored);
    if (parsed?.state) {
      parsed.state.token = newToken;
      localStorage.setItem("geass-auth", JSON.stringify(parsed));
    }
  } catch {
    // ignore
  }
}

/**
 * Get refreshToken from Zustand persisted storage
 */
function getStoredRefreshToken(): string | null {
  if (typeof window === "undefined") return null;
  try {
    const stored = localStorage.getItem("geass-auth");
    if (!stored) return null;
    return JSON.parse(stored)?.state?.refreshToken || null;
  } catch {
    return null;
  }
}

/**
 * Request interceptor - Auto inject token
 */
axiosInstance.interceptors.request.use(
  (config) => {
    const token = getStoredToken();
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
    return config;
  },
  (error) => Promise.reject(error)
);

/**
 * Response interceptor - Auto unwrap response data
 */
let isHandlingAuthError = false;

/**
 * 单飞刷新 (single-flight): 并发 401 共享同一次刷新请求。
 *
 * 修复旧实现的漏洞: 旧版用 isRefreshing 布尔量, 刷新期间到达的其他 401
 * 直接落到 handleTokenExpired → 并发请求时误登出 + 硬跳首页。
 * 新语义 (对齐 iOS SessionAuthority):
 *   1. 已被别的请求刷新过 (存储里 token != 我用的旧 token) → 直接复用
 *   2. 已有刷新在飞 → await 同一个 Promise, 拿同一结果
 *   3. 都没有 → 自己发起, 成功写回存储, 失败返回 null (由调用侧登出)
 */
let refreshPromise: Promise<string | null> | null = null;

async function refreshAccessToken(oldToken: string | null): Promise<string | null> {
  const current = getStoredToken();
  if (current && oldToken && current !== oldToken) {
    return current; // 别的请求已刷新过, 复用
  }
  if (refreshPromise) {
    return refreshPromise; // 等在飞的那次
  }
  refreshPromise = (async () => {
    try {
      const storedRefresh = getStoredRefreshToken();
      if (!storedRefresh) return null;
      const res = await axios.post(`${apiConfig.baseURL}/api/auth/refresh`, {
        refreshToken: storedRefresh,
      });
      const newToken = res.data?.accessToken;
      if (!newToken) return null;
      updateStoredToken(newToken);
      return newToken as string;
    } catch {
      return null;
    }
  })();
  const result = await refreshPromise;
  refreshPromise = null;
  return result;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
axiosInstance.interceptors.response.use(
  (response: AxiosResponse): any => {
    return response.data;
  },
  async (error) => {
    const originalRequest = error.config;

    // 认证端点 (/api/auth/*) 的 401 是凭据错误 (非 token 过期), 不走刷新/登出,
    // 直接把错误体返回给业务层 (登录框展示 message)。
    if (error.response?.status === 401 && originalRequest?.url?.includes("/api/auth/")) {
      return error.response.data ?? Promise.reject(error);
    }

    if (error.response?.status === 401 && originalRequest && !originalRequest._retry) {
      originalRequest._retry = true;
      const oldToken =
        typeof originalRequest.headers?.Authorization === "string"
          ? originalRequest.headers.Authorization.replace("Bearer ", "")
          : null;
      const newToken = await refreshAccessToken(oldToken);
      if (newToken) {
        originalRequest.headers.Authorization = `Bearer ${newToken}`;
        return axiosInstance(originalRequest);
      }
      // 刷新失败 (refresh token 也过期/无效) → 清除登录状态
      handleTokenExpired("Session expired, please login again");
      throw new Error("Session expired");
    }

    if (error.response?.status === 401) {
      // 重试后仍 401 (权限不足等) → 过期流程
      handleTokenExpired("Session expired, please login again");
      throw new Error("Session expired");
    }

    // Other errors: return response data if it has a message field
    if (
      error.response?.data &&
      typeof error.response.data === "object" &&
      "message" in error.response.data
    ) {
      return error.response.data;
    }

    throw error;
  }
);

/**
 * Handle token expiration
 */
function handleTokenExpired(message: string) {
  if (isHandlingAuthError) return;
  isHandlingAuthError = true;

  if (typeof window !== "undefined") {
    localStorage.removeItem("geass-auth");
    console.warn("[Auth]", message || "Session expired");
    window.location.href = "/";
  }

  setTimeout(() => {
    isHandlingAuthError = false;
  }, 3000);
}

/**
 * Export custom Axios instance
 */
const service: CustomAxiosInstance = {
  post: async <T = unknown>(url: string, data?: unknown): Promise<T> => {
    const res = await axiosInstance.post<unknown, T>(url, data);
    return res;
  },
  get: async <T = unknown>(url: string): Promise<T> => {
    const res = await axiosInstance.get<unknown, T>(url);
    return res;
  },
};

export default service;

/**
 * orval mutator — orval 生成的每个 API 函数底层都走这里。
 *
 * 直接复用上面配好拦截器的 axiosInstance, 因此自动获得:
 *   - token 注入 (请求拦截器)
 *   - 401 + X-Token-Expired → 刷新 (响应拦截器)
 *   - 裸 body 解包 (响应拦截器 return response.data)
 *
 * 注: 响应拦截器已把 resolve 值改成 HTTP body (而非 AxiosResponse),
 * 新 Go BFF 返回裸 body, 故这里拿到的就是最终 DTO; 需 cast 绕过 axios 静态类型。
 */
export const orvalMutator = <T>(config: AxiosRequestConfig): Promise<T> => {
  return axiosInstance(config) as unknown as Promise<T>;
};
