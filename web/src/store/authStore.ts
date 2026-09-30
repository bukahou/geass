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
  setUser: (user: AuthUser | null) => void;
  setToken: (token: string | null, expiresIn?: number) => void;
  login: (user: AuthUser, token: string, refreshToken: string, expiresIn?: number) => void;
  logout: () => void;
  checkTokenExpiry: () => boolean;
  setLoading: (loading: boolean) => void;
  hydrate: () => void;
  updateUser: (updates: Partial<AuthUser>) => void;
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

// ========== Selectors ==========

/**
 * 获取当前用户的权限集。未登录返回空数组。
 *
 * ⭐ 空数组既表示"未登录"也表示"已登录但无权限" —— 这两者在【渲染】
 * 这个用途上没有区别, 都是"不显示需要权限的入口"。
 * ⚠️ 需要区分时请用 user 本身是否为 null。
 */
export const useUserPermissions = (): string[] => {
  const user = useAuthStore((state) => state.user);
  return user?.permissions ?? [];
};

/**
 * 检查是否具备某权限。
 *
 * ⛔ 只精确匹配与单个 `*`, 不做 `content:*` 这类部分通配 ——
 * 与后端同一规则。前端若比后端宽松, 表现是"按钮能点但 403";
 * 若比后端严格, 表现是"有权限却看不到入口"。两种都是 bug,
 * 而唯一能保证一致的做法是【用同一条最简单的规则】。
 *
 * ⚠️ 这是【渲染判断】不是门禁 —— 真正的门禁在网关。
 * 绕过它不会多拿到任何数据。
 */
export const useHasPermission = (perm: string): boolean => {
  const permissions = useUserPermissions();
  return permissions.includes("*") || permissions.includes(perm);
};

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
