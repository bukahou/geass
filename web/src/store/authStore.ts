/**
 * ========================================
 * Auth Store (Zustand)
 * ========================================
 * 认证状态管理，支持 Token 持久化和 SSR
 *
 * ⭐ 用户类型直接用 v2 契约的 AuthUser, ⛔ 不再映射成自造的 User —— 那层映射当初是
 *   为了"改动最小"做的兼容, 改版裁定不留兼容层 (2026-09-30)。
 */
import { registerTokenSink } from "@/api/core/request";
import { clearAccountStorage } from "@/api/core/accountStorage";
import { AUTH_STORAGE_KEY } from "@/api/core/authStorageKey";
import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
import type { AuthUser } from "@/api/v2/generated/model";

// ========== Types ==========

interface AuthState {
  // 状态
  user: AuthUser | null;
  token: string | null; // accessToken (放 Authorization)
  refreshToken: string | null; // 长期 token, 用于换新 accessToken
  isLoading: boolean;
  isAuthenticated: boolean;
  tokenExpiry: number | null; // Token 过期时间戳

  // 方法
  login: (user: AuthUser, token: string, refreshToken: string, expiresIn?: number) => void;
  logout: () => void;
  checkTokenExpiry: () => boolean;
  updateUser: (updates: Partial<AuthUser>) => void;
}

// ========== Constants ==========

const STORAGE_KEY = AUTH_STORAGE_KEY;

/**
 * 会话窗口 —— 超过它就认定这次登录彻底作废, 需要重新登录。
 *
 * ⚠️ 这【不是】access token 的有效期。access 只活 1 小时, 过期由 request.ts 的
 * 401 单飞刷新透明续上, 用户无感; 真正决定"还能不能续"的是 refresh token
 * (服务端 30 天)。
 *
 * 取 7 天而非 30 天是刻意的保守: 宁可让用户早一点重新登录, 也不要在凭证其实
 * 已经失效时还显示成登录态。误差方向是安全的。
 */
const DEFAULT_TOKEN_EXPIRY = 7 * 24 * 60 * 60 * 1000;

// ========== Store ==========

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      // 初始状态
      user: null,
      token: null,
      refreshToken: null,
      isLoading: false,
      isAuthenticated: false,
      tokenExpiry: null,

      // 登录
      // expiresIn = 【会话窗口】毫秒数, 不是 access token 的有效期。
      // 两条登录路径 (密码 / akasha OIDC) 都不传, 统一用默认值 —— 传了 access
      // 的 1 小时进来, 用户就会在一小时后刷新页面时被 checkTokenExpiry 登出。
      login: (user, token, refreshToken, expiresIn = DEFAULT_TOKEN_EXPIRY) => {
        const tokenExpiry = Date.now() + expiresIn;
        set({
          user,
          token,
          refreshToken,
          tokenExpiry,
          isAuthenticated: true,
          isLoading: false,
        });
      },

      // 登出
      logout: () => {
        clearAccountStorage();
        set({
          user: null,
          token: null,
          refreshToken: null,
          tokenExpiry: null,
          isAuthenticated: false,
          isLoading: false,
        });
      },

      // 检查 Token 是否过期
      // 页面加载 (onRehydrateStorage) 时调用: 只判定【会话窗口】是否走完。
      // access token 早就过期是常态 —— 那由 401 拦截器续, 不该在这里登出。
      checkTokenExpiry: () => {
        const { tokenExpiry, token } = get();

        // 没有 token 或没有过期时间
        if (!token || !tokenExpiry) {
          return false;
        }

        // 检查是否过期
        if (Date.now() > tokenExpiry) {
          // Token 已过期，自动登出
          get().logout();
          return false;
        }

        return true;
      },


      // 更新用户信息（部分更新）
      updateUser: (updates) => {
        const { user } = get();
        if (user) {
          set({ user: { ...user, ...updates } });
        }
      },
    }),
    {
      name: STORAGE_KEY,
      /*
       * ⭐ version 2 = 用户结构换成 AuthUser (id / avatarUrl …)。
       * 浏览器里存着旧结构 (userID / avatar …) 的登录态, 读进来就是字段对不上。
       * ⇒ 版本不符时【整个作废】, 等价于让大家重新登录一次。
       * ⛔ 不做字段迁移 —— 那又是一层兼容; ⛔ 也不改 STORAGE_KEY —— 旧键会永远留在用户浏览器里。
       * ⚠️ request.ts 按 STORAGE_KEY 读 state.token / state.refreshToken, 这两个字段名不能动。
       */
      version: 2,
      migrate: () => ({
        user: null,
        token: null,
        refreshToken: null,
        tokenExpiry: null,
        isAuthenticated: false,
      }),
      storage: createJSONStorage(() => {
        // SSR 安全: 服务端返回空存储
        if (typeof window === "undefined") {
          return {
            getItem: () => null,
            setItem: () => {},
            removeItem: () => {},
          };
        }
        return localStorage;
      }),
      // 只持久化必要的字段
      partialize: (state) => ({
        user: state.user,
        token: state.token,
        refreshToken: state.refreshToken,
        tokenExpiry: state.tokenExpiry,
        isAuthenticated: state.isAuthenticated,
      }),
      // 水合完成后检查 token 有效性
      onRehydrateStorage: () => (state) => {
        if (state) {
          state.checkTokenExpiry();
        }
      },
    }
  )
);

// ========== Exports ==========

export default useAuthStore;

// ⭐ 把 store 注册为 token 的接收方: 401 刷新 / 改密重签 / 改邮箱重签 写回存储的同时
// 也更新内存, 否则 persist 的下一次序列化会用内存里的旧 token 覆盖存储 (2026-09-06 生产实测)。
registerTokenSink((token, refresh) => {
  useAuthStore.setState((s) => ({
    token,
    refreshToken: refresh ?? s.refreshToken,
    isAuthenticated: true,
  }));
});
