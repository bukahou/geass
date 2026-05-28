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
const DEFAULT_TOKEN_EXPIRY = 7 * 24 * 60 * 60 * 1000; // 7 days in ms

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
