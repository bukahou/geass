/**
 * ========================================
 * Auth Store (Zustand)
 * ========================================
 * 认证状态管理，支持 Token 持久化和 SSR
 *
 * ⭐ 用户类型直接用 v2 契约的 AuthUser, ⛔ 不再映射成自造的 User —— 那层映射当初是
 *   为了"改动最小"做的兼容, 改版裁定不留兼容层 (2026-09-30)。
 */
import { registerRenewed } from "@/api/core/renewal";
import { clearAccountStorage } from "@/api/core/accountStorage";
import { AUTH_STORAGE_KEY } from "@/api/core/authStorageKey";
import { forgetPasswordChange } from "@/api/core/unansweredPasswordChange";
import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
import type { AuthUser } from "@/api/v2/generated/model";

// ========== Types ==========

export interface PasswordChanged {
  /** 新密码在别处泄露过 */
  breached: boolean;
}

interface AuthState {
  // 状态
  user: AuthUser | null;
  token: string | null; // accessToken (放 Authorization)
  refreshToken: string | null; // 长期 token, 用于换新 accessToken
  isLoading: boolean;
  isAuthenticated: boolean;
  /** 刚在这一页改好密码才退出的, 登录页据此说一句; 登录之后就没了。只在这一页的内存里: 别的标签页跟着退出, 不各说一遍 */
  passwordChanged: PasswordChanged | null;

  // 方法
  login: (user: AuthUser, token: string, refreshToken: string) => void;
  logout: (passwordChanged?: PasswordChanged) => void;
  updateUser: (updates: Partial<AuthUser>) => void;
}

// ========== Constants ==========

const STORAGE_KEY = AUTH_STORAGE_KEY;

const SIGNED_OUT = { user: null, token: null, refreshToken: null, isAuthenticated: false };

// ========== Store ==========

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      // 初始状态
      ...SIGNED_OUT,
      isLoading: false,
      passwordChanged: null,

      // 登录
      // ⭐ 登录多久有效只由服务器定 (每次续期顺延), ⛔ 网页不自己记期限、不自己到点登出
      login: (user, token, refreshToken) => {
        forgetPasswordChange();
        set({ user, token, refreshToken, isAuthenticated: true, isLoading: false, passwordChanged: null });
      },

      // 登出
      logout: (passwordChanged) => {
        clearAccountStorage();
        forgetPasswordChange();
        set({ ...SIGNED_OUT, isLoading: false, passwordChanged: passwordChanged ?? null });
      },

      // 更新用户信息（部分更新）
      // ⚠️ 每次写存储都是连令牌整份写回, 所以先以存着的为准: 这一页手里的令牌可能已经被别的标签页换掉,
      //   把旧的写回去, 下次续期就会被当成被盗, 全部设备都被登出。内容没变就不写。
      updateUser: (updates) => {
        adoptStored();
        const { user } = get();
        // 晚到的资料是另一个人的 (期间退出、换了账号): 丢掉
        if (!user || (updates.id && updates.id !== user.id)) return;
        const next = { ...user, ...updates };
        if (JSON.stringify(next) !== JSON.stringify(user)) set({ user: next });
      },
    }),
    {
      name: STORAGE_KEY,
      /*
       * ⭐ version 2 = 用户结构换成 AuthUser (id / avatarUrl …)。
       * 浏览器里存着旧结构 (userID / avatar …) 的登录态, 读进来就是字段对不上。
       * ⇒ 版本不符时【整个作废】, 等价于让大家重新登录一次。
       * ⛔ 不做字段迁移 —— 那又是一层兼容; ⛔ 也不改 STORAGE_KEY —— 旧键会永远留在用户浏览器里。
       * ⚠️ api/core/renewal.ts 按 STORAGE_KEY 读 state.token / state.refreshToken, 这两个字段名不能动。
       */
      version: 2,
      migrate: () => SIGNED_OUT,
      // 存储里没有 = 没登录 (缺省的合并会留着内存里原来那一份)
      merge: (persisted, current) => ({ ...current, ...((persisted as Partial<AuthState> | undefined) ?? SIGNED_OUT) }),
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
        isAuthenticated: state.isAuthenticated,
      }),
    }
  )
);

// ========== Exports ==========

export default useAuthStore;

/** 以存储里那一份为准: 只读, 不写回 */
function adoptStored() {
  void useAuthStore.persist.rehydrate();
}

registerRenewed(adoptStored);

// 别的标签页续期、登录、退出、改资料时跟着变 (浏览器只通知别的标签页; 整个清空时 key 是 null)
if (typeof window !== "undefined") {
  window.addEventListener("storage", (e) => {
    if (e.key === AUTH_STORAGE_KEY || e.key === null) adoptStored();
  });
  // 后退 (前进) 回来时浏览器可能把整页从缓存里恢复, 内存还是离开时的样子, 而这期间也许登录了、退出了。
  // ⚠️ 等这个事件处理完再读: Next 的路由也在这个事件里恢复自己, 会丢掉在它之前发起的跳转 (该去登录页、该离开登录页的就停在原地)
  window.addEventListener("pageshow", (e) => {
    if (e.persisted) setTimeout(adoptStored);
  });
}
