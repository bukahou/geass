/**
 * ========================================
 * Auth Store (Zustand)
 * ========================================
 * 认证状态管理，支持 Token 持久化和 SSR
 */
import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
import type { User } from "@/types/auth";

// ========== Types ==========

interface AuthState {
  // 状态
  user: User | null;
  token: string | null; // accessToken (放 Authorization)
  refreshToken: string | null; // 长期 token, 用于换新 accessToken
  isLoading: boolean;
  isAuthenticated: boolean;
  tokenExpiry: number | null; // Token 过期时间戳

  // 方法
  setUser: (user: User | null) => void;
  setToken: (token: string | null, expiresIn?: number) => void;
  login: (user: User, token: string, refreshToken: string, expiresIn?: number) => void;
  logout: () => void;
  checkTokenExpiry: () => boolean;
  setLoading: (loading: boolean) => void;
  hydrate: () => void;
  updateUser: (updates: Partial<User>) => void;
}

// ========== Constants ==========

const STORAGE_KEY = "geass-auth";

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

      // 设置用户
      setUser: (user) => {
        set({
          user,
          isAuthenticated: !!user,
        });
      },

      // 设置 Token
      setToken: (token, expiresIn = DEFAULT_TOKEN_EXPIRY) => {
        const tokenExpiry = token ? Date.now() + expiresIn : null;
        set({
          token,
          tokenExpiry,
          isAuthenticated: !!token,
        });
      },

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

      // 设置加载状态
      setLoading: (loading) => {
        set({ isLoading: loading });
      },

      // 水合 (SSR -> CSR)
      hydrate: () => {
        const { checkTokenExpiry } = get();
        // 检查 token 是否有效
        checkTokenExpiry();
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

// ========== Selectors ==========

/**
 * 获取用户角色数字 (用于权限判断)
 * role: 3 = admin, 2 = vip, 1 = user, 0 = 未登录
 */
export const useUserRole = () => {
  const user = useAuthStore((state) => state.user);
  if (!user) return 0;
  return typeof user.role === "number" ? user.role : 0;
};

/**
 * 检查是否有足够权限
 */
export const useHasRole = (requiredRole: number) => {
  const role = useUserRole();
  return role >= requiredRole;
};

// ========== Exports ==========

export default useAuthStore;
