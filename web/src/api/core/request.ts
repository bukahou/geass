/**
 * ========================================
 * HTTP Request Client
 * ========================================
 */
import axios, { AxiosInstance, AxiosResponse, AxiosRequestConfig } from "axios";
import { apiConfig } from "./config";
import { ApiError, isApiErrorBody } from "./error";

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
// ⭐⭐ token 的【唯一真理源是 zustand store】, localStorage 只是它的持久化副本。
//
// 2026-09-06 生产实测的坑: 这里直接改 localStorage 之后, 任何一次 store 变更
// (比如改邮箱成功后 updateUser) 都会让 zustand 的 persist 把【内存里的旧 token】
// 重新序列化写回 localStorage —— 于是新 token 被静默覆盖, 下一次请求 401。
// 401 刷新路径其实一直有同样的潜伏问题, 只是刷新后很少紧跟着 store 变更。
//
// 修法: 写完存储后同步通知 store (由 authStore 在模块加载时注册 sink),
// 让内存与存储一致。⛔ 不在这里直接 import store —— store → api → request 会成环。
type TokenSink = (token: string, refresh?: string | null) => void;
let tokenSink: TokenSink | null = null;

/** authStore 注册: 收到新 token 时同步更新内存状态。 */
export function registerTokenSink(fn: TokenSink) {
  tokenSink = fn;
}

// ⭐ 导出给改密 / 改邮箱用: 后端在这两处会吊销全部会话并为当前设备重签一对新 token,
// 前端若不覆盖存储, 用户下一次请求就掉线。
export function updateStoredToken(newToken: string, newRefresh?: string | null) {
  if (typeof window === "undefined") return;

  try {
    const stored = localStorage.getItem("geass-auth");
    if (!stored) return;

    const parsed = JSON.parse(stored);
    if (parsed?.state) {
      parsed.state.token = newToken;
      // ⭐ 轮换后的新 refresh 也要写回 —— ⚠️ 服务端启用轮换后, 旧 refresh
      // 用过即失效; 不写回的话下一次刷新必然失败 → 用户被登出。
      // ⚠️ newRefresh 为空时【保持原值】: 对不轮换的服务端完全兼容,
      // 所以本改动可以先于后端单独上线。
      if (newRefresh) {
        parsed.state.refreshToken = newRefresh;
      }
      localStorage.setItem("geass-auth", JSON.stringify(parsed));
    }
  } catch {
    // ignore
  }
  // ⭐ 同步内存, 否则下一次 persist 会用旧值覆盖上面刚写的存储。
  tokenSink?.(newToken, newRefresh);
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

/** 跨 tab 刷新锁的名字。同一浏览器下所有 tab 共用。 */
const REFRESH_LOCK = "geass-auth-refresh";

/**
 * withCrossTabLock 让【整个浏览器】同时只有一次刷新在飞。
 *
 * # 为什么模块级的 refreshPromise 不够
 *
 * 它只在【单个 JS 上下文】内单飞 —— 每个 tab 是独立上下文, 各有各的变量。
 * 两个 tab 同时触发刷新时, 两次请求都会发出去。
 *
 * ⚠️ 而服务端启用【轮换 + 重放即吊销】之后, 这会变成一次真实故障:
 * 先到的一方轮换成功, 后到的一方带着已失效的旧 token ——
 * 在服务端看来那就是一次重放, 后果是【该用户全部会话被吊销】。
 *
 * ⭐ 所以这个锁不是优化, 是轮换的前置条件。
 *
 * # 实现
 *
 * Web Locks API 正是为此设计的, 且天然跨 tab。⚠️ 不可用时【降级为直接执行】
 * 而不是报错 —— 刷新失败的代价(登出)比锁不住的代价(偶发吊销)更确定地伤人,
 * 而且不支持 Web Locks 的环境本来也很少同时开多个 tab。
 */
async function withCrossTabLock<T>(fn: () => Promise<T>): Promise<T> {
  // ⚠️ 用 window 判定而【不是】navigator: Node 21+ 有全局 navigator 对象,
  // 所以 `typeof navigator !== "undefined"` 在 SSR/预渲染下【为真】——
  // 它判不出"是不是浏览器"。window 才判得出。
  //
  // ⚠️ 更正记录: 我一度以为这处能修掉构建时的 Error: ENVIRONMENT_FALLBACK。
  // ⛔ 那是错的 —— 本地 A/B 实测(撤掉本文件全部改动后重建)确认那条报错
  // 【改动前就存在】, 与本处无关。它非致命, 属于另一个待查项。
  if (typeof window === "undefined") {
    return fn();
  }
  const locks = window.navigator?.locks;
  if (!locks?.request) {
    return fn();
  }
  return locks.request(REFRESH_LOCK, fn);
}

async function refreshAccessToken(oldToken: string | null): Promise<string | null> {
  const current = getStoredToken();
  if (current && oldToken && current !== oldToken) {
    return current; // 别的请求已刷新过, 复用
  }
  if (refreshPromise) {
    return refreshPromise; // 等在飞的那次
  }
  refreshPromise = withCrossTabLock(async () => {
    // ⚠️ 拿到锁之后【重新读一次】存储 —— 等锁期间别的 tab 可能已经刷过了。
    // ⛔ 不重读的话, 我们会拿一个已经被轮换掉的 refresh 去请求,
    // 而那在服务端【看起来就是一次重放】—— 会触发全部会话吊销。
    const afterLock = getStoredToken();
    if (afterLock && oldToken && afterLock !== oldToken) {
      return afterLock;
    }

    try {
      const storedRefresh = getStoredRefreshToken();
      if (!storedRefresh) return null;
      const res = await axios.post(`${apiConfig.baseURL}/api/auth/refresh`, {
        refreshToken: storedRefresh,
      });
      const newToken = res.data?.accessToken;
      if (!newToken) return null;
      // ⭐ 服务端启用轮换后会返回新 refresh; 未启用时该字段缺席, 保持原值。
      updateStoredToken(newToken, res.data?.refreshToken ?? null);
      return newToken as string;
    } catch {
      return null;
    }
  });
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

    // 认证端点 (/api/auth/*) 的 401 多半是凭据错误 (密码错、验证码错), 不走刷新/登出,
    // 以 ApiError 抛给业务层 (登录框用 toUserMessage 展示后端的 message)。
    // ⚠️ 但同一组端点里也有要带 token 的 (登录设备列表、退出): token 过期时后端带
    //   X-Token-Expired: true —— 那种 401 要照常走下面的刷新, 否则过期后进「登录设备」页永远不会续期。
    if (error.response?.status === 401 && originalRequest?.url?.includes("/api/auth/") && !isTokenExpired(error)) {
      throw isApiErrorBody(error.response.data) ? new ApiError(error.response.data) : error;
    }

    // ⭐ 访客 (没带 token) 的 401: 只是"这个要登录", ⛔ 不走刷新 / 过期流程 ——
    //   过期流程会清登录态并跳回首页, 若首页本身触发了这个请求就成了无限刷新。
    if (error.response?.status === 401 && !originalRequest?.headers?.Authorization) {
      throw isApiErrorBody(error.response.data) ? new ApiError(error.response.data) : error;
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

    // ⭐⭐ 其余错误响应一律【抛出】ApiError (带后端的 code / message / traceId), ⛔ 不当作正常值返回。
    //
    // ⚠️ 2026-09-30 之前这里是 `return error.response.data` —— 把错误体当成功结果交给调用方。
    //   那是旧站的约定 (每个 API 封装自己用 isApiErrorBody 检查)。改版后页面直接调生成的函数,
    //   没有人做那层检查, 于是: 取数失败被显示成"这里还没有作品", 收藏失败时按钮不回滚,
    //   404 的错误体被当成作品数据去渲染 —— 所有失败处理都形同虚设, 且零报错。
    if (isApiErrorBody(error.response?.data)) {
      throw new ApiError(error.response.data);
    }

    throw error;
  }
);

/**
 * 后端在 token【过期】(而非无效、凭据错误) 时带 X-Token-Expired: true (CORS 已暴露此头)。
 * 只有这种 401 值得拿 refresh token 换新 token。
 */
function isTokenExpired(error: { response?: { headers?: Record<string, unknown> } }): boolean {
  return error.response?.headers?.["x-token-expired"] === "true";
}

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
export const orvalMutator = <T>(config: AxiosRequestConfig, options?: AxiosRequestConfig): Promise<T> => {
  // options: 调用方追加的请求选项 (如页面关闭前的上报改走 fetch keepalive), 覆盖生成代码的同名项
  return axiosInstance({ ...config, ...options }) as unknown as Promise<T>;
};
