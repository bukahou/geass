/**
 * ========================================
 * HTTP Request Client
 * ========================================
 */
import axios, { AxiosInstance, AxiosResponse, AxiosRequestConfig } from "axios";
import { apiConfig } from "./config";
import { apiErrorOf } from "./error";
import { clearAccountStorage } from "./accountStorage";
import { AUTH_STORAGE_KEY } from "./authStorageKey";
import { hasStoredLogin, renewAccessToken, storedToken } from "./renewal";
import { unansweredPasswordChange } from "./unansweredPasswordChange";

declare module "axios" {
  interface AxiosRequestConfig {
    /** 这个请求发出时已经占着续期的锁 (withCrossTabLock), 只有让整套登录作废的那两个请求有 */
    holdsRenewalLock?: boolean;
  }
}

/**
 * Create base Axios instance
 */
const axiosInstance: AxiosInstance = axios.create({
  baseURL: apiConfig.baseURL,
  timeout: apiConfig.timeout,
});

/**
 * Request interceptor - Auto inject token
 */
axiosInstance.interceptors.request.use(
  (config) => {
    const token = storedToken();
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

axiosInstance.interceptors.response.use(
  // 拦截器把 response 换成 response.data 往下交; axios 的类型要求这里仍返回 AxiosResponse, 只能用 any 跳过
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (response: AxiosResponse): any => {
    return response.data;
  },
  async (error) => {
    const originalRequest = error.config;

    // 认证端点 (/api/auth/*) 的 401 多半是凭据错误 (密码错、验证码错), 不走刷新/登出,
    // 以 ApiError 抛给业务层 (登录、注册这些页面按 reason 选文字, 见 components/auth/failure)。
    // ⚠️ 但同一组端点里也有要带 token 的 (登录设备列表、退出): token 过期时后端带
    //   X-Token-Expired: true —— 那种 401 要照常走下面的刷新, 否则过期后进「登录设备」页永远不会续期。
    if (error.response?.status === 401 && originalRequest?.url?.includes("/api/auth/") && !isTokenExpired(error)) {
      throw apiErrorOf(error.response) ?? error;
    }

    // ⭐ 访客 (没带 token) 的 401: 只是"这个要登录", ⛔ 不走刷新 / 过期流程 ——
    //   过期流程会清登录态并跳回首页, 若首页本身触发了这个请求就成了无限刷新。
    if (error.response?.status === 401 && !originalRequest?.headers?.Authorization) {
      throw apiErrorOf(error.response) ?? error;
    }

    // ⚠️ keepalive = 页面正在离开时发的最后一次上报: ⛔ 不去续期 —— 续到的新令牌来不及存下, 手里的旧令牌却已经作废,
    //   下次打开再用它会被当成被盗。丢的只是这一次上报 (播放中每 10 秒、暂停时都已报过)。
    if (error.response?.status === 401 && originalRequest?.fetchOptions?.keepalive) {
      throw apiErrorOf(error.response) ?? error;
    }

    if (error.response?.status === 401 && originalRequest && !originalRequest._retry) {
      originalRequest._retry = true;
      const oldToken =
        typeof originalRequest.headers?.Authorization === "string"
          ? originalRequest.headers.Authorization.replace("Bearer ", "")
          : null;
      // 没续成但登录还有效时这里直接抛出: 只有这次请求失败, 不登出
      const newToken = await renewAccessToken(oldToken, originalRequest.holdsRenewalLock);
      if (newToken) {
        originalRequest.headers.Authorization = `Bearer ${newToken}`;
        return axiosInstance(originalRequest);
      }
      // 已经退出了 (刚在这里或别的标签页点了退出、改了密码): 只有这次请求失败, 页面照没登录的样子画, ⛔ 不整页跳回首页
      if (!hasStoredLogin()) throw apiErrorOf(error.response) ?? error;
      // 服务器说这次登录不再有效 → 清除登录状态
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
    throw apiErrorOf(error.response) ?? error;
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
    localStorage.removeItem(AUTH_STORAGE_KEY);
    clearAccountStorage();
    console.warn("[Auth]", message || "Session expired");
    // 刚改过密码而没等到回答的, 回到那一页: 没登录进不去, 外壳带去登录页, 那里说清楚
    window.location.href = unansweredPasswordChange() ?? "/";
  }

  setTimeout(() => {
    isHandlingAuthError = false;
  }, 3000);
}

/**
 * orval mutator — orval 生成的每个 API 函数底层都走这里。
 *
 * 直接复用上面配好拦截器的 axiosInstance, 因此自动获得:
 *   - token 注入 (请求拦截器)
 *   - 401 → 刷新 (响应拦截器; /api/auth/* 只在带 X-Token-Expired 时刷新)
 *   - 裸 body 解包 (响应拦截器 return response.data)
 *
 * 注: 响应拦截器已把 resolve 值改成 HTTP body (而非 AxiosResponse),
 * 新 Go BFF 返回裸 body, 故这里拿到的就是最终 DTO; 需 cast 绕过 axios 静态类型。
 */
export const orvalMutator = <T>(config: AxiosRequestConfig, options?: AxiosRequestConfig): Promise<T> => {
  // options: 调用方追加的请求选项 (如页面关闭前的上报改走 fetch keepalive), 覆盖生成代码的同名项
  return axiosInstance({ ...config, ...options }) as unknown as Promise<T>;
};
