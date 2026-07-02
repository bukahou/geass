/**
 * ========================================
 * Favorite Store (Zustand)
 * ========================================
 * 收藏状态管理 — 乐观更新版 (对齐 iOS FavoriteService 语义):
 *
 *   1. 点击立即翻转 UI (不等网络)
 *   2. 400ms 防抖: 连点只把"最终期望态"发一次 (add/remove, 幂等)
 *   3. add 409(已存在) / remove 404(不存在) 视作成功
 *   4. 同步失败且用户期间未再翻转 → 回滚
 *   5. displayCount = 服务端基准数 + 我的操作增量 (详情页收藏数实时变, 不重拉)
 */
import { create } from "zustand";
import {
  addFavorite,
  removeFavorite,
  batchCheckFavorites,
  type MediaType,
} from "@/api/favorites";

// ========== 防抖同步 (模块级, 不进 zustand 状态) ==========

const pendingSync = new Map<string, ReturnType<typeof setTimeout>>();
const SYNC_DEBOUNCE_MS = 400;

function favKey(mediaType: MediaType, mediaId: number): string {
  return `${mediaType}:${mediaId}`;
}

// ========== Types ==========

interface FavoriteState {
  /** 当前(乐观)收藏态: key → bool */
  favoriteStates: Record<string, boolean>;
  /** 首次服务端态: 算收藏数增量用 (我新增 +1 / 取消我原有的 -1) */
  initialStates: Record<string, boolean>;
  error: string | null;

  isFavorited: (mediaType: MediaType, mediaId: number) => boolean;
  /** 详情页展示的收藏数 = 服务端基准 + 我的操作增量 */
  displayCount: (mediaType: MediaType, mediaId: number, baseCount: number) => number;
  /** 乐观翻转 + 防抖同步。立即返回新状态 (不等网络)。 */
  toggle: (mediaType: MediaType, mediaId: number) => Promise<boolean>;
  /** 批量查服务端态 (列表页图标用); 不覆盖用户已本地操作过的项 */
  batchCheck: (mediaType: MediaType, mediaIds: number[]) => Promise<void>;
  /** 直接设置本地态 (收藏页删除后同步等场景) */
  setFavorited: (mediaType: MediaType, mediaId: number, favorited: boolean) => void;
  clearAll: () => void;
}

// ========== Store ==========

export const useFavoriteStore = create<FavoriteState>()((set, get) => ({
  favoriteStates: {},
  initialStates: {},
  error: null,

  isFavorited: (mediaType, mediaId) => {
    return get().favoriteStates[favKey(mediaType, mediaId)] ?? false;
  },

  displayCount: (mediaType, mediaId, baseCount) => {
    const k = favKey(mediaType, mediaId);
    const { favoriteStates, initialStates } = get();
    const current = favoriteStates[k];
    const initial = initialStates[k];
    if (current === undefined || initial === undefined) return baseCount;
    const delta = (current ? 1 : 0) - (initial ? 1 : 0);
    return Math.max(0, baseCount + delta);
  },

  toggle: async (mediaType, mediaId) => {
    const k = favKey(mediaType, mediaId);
    const desired = !(get().favoriteStates[k] ?? false);

    // 乐观翻转; 没查到初始态时以反值兜底, 让增量计算成立
    set((state) => ({
      favoriteStates: { ...state.favoriteStates, [k]: desired },
      initialStates:
        state.initialStates[k] === undefined
          ? { ...state.initialStates, [k]: !desired }
          : state.initialStates,
      error: null,
    }));

    // 防抖: 取消上一个未发出的同步, 只发最终态
    const prev = pendingSync.get(k);
    if (prev) clearTimeout(prev);
    pendingSync.set(
      k,
      setTimeout(() => {
        pendingSync.delete(k);
        void syncFavorite(mediaType, mediaId, desired);
      }, SYNC_DEBOUNCE_MS)
    );

    return desired;
  },

  batchCheck: async (mediaType, mediaIds) => {
    if (mediaIds.length === 0) return;
    try {
      const { favoritedIds } = await batchCheckFavorites({ mediaType, mediaIds });
      const favoritedSet = new Set(favoritedIds);
      set((state) => {
        const favoriteStates = { ...state.favoriteStates };
        const initialStates = { ...state.initialStates };
        for (const id of mediaIds) {
          const k = favKey(mediaType, id);
          const server = favoritedSet.has(id);
          // 用户已本地操作过则不覆盖当前态, 只补记初始态
          if (initialStates[k] === undefined) initialStates[k] = server;
          if (favoriteStates[k] === undefined) favoriteStates[k] = server;
        }
        return { favoriteStates, initialStates };
      });
    } catch (error) {
      console.error("Batch check favorites failed:", error);
    }
  },

  setFavorited: (mediaType, mediaId, favorited) => {
    const k = favKey(mediaType, mediaId);
    set((state) => ({
      favoriteStates: { ...state.favoriteStates, [k]: favorited },
    }));
  },

  clearAll: () => {
    pendingSync.forEach((timer) => clearTimeout(timer));
    pendingSync.clear();
    set({ favoriteStates: {}, initialStates: {}, error: null });
  },
}));

// ========== 服务端同步 (防抖回调) ==========

/**
 * 把最终期望态同步到服务端。
 * request.ts 对带 message 的业务错误 (409/404) 会 resolve 而非 throw →
 * 不抛异常即视为成功 (add 已存在 / remove 不存在都算达成期望态)。
 * 真失败 (网络/5xx throw) 且用户期间未再翻转 → 回滚。
 */
async function syncFavorite(mediaType: MediaType, mediaId: number, desired: boolean) {
  const k = favKey(mediaType, mediaId);
  try {
    if (desired) {
      await addFavorite({ mediaType, mediaId });
    } else {
      await removeFavorite({ mediaType, mediaId });
    }
  } catch (error) {
    const state = useFavoriteStore.getState();
    if (state.favoriteStates[k] === desired) {
      // 用户期间未再翻转才回滚, 避免覆盖更新的操作
      useFavoriteStore.setState((s) => ({
        favoriteStates: { ...s.favoriteStates, [k]: !desired },
        error: "收藏同步失败",
      }));
    }
    console.error("Favorite sync failed:", error);
  }
}

// ========== Hooks ==========

/** 便捷 Hook: 检查单个媒体是否已收藏 (乐观态) */
export function useIsFavorited(mediaType: MediaType, mediaId: number): boolean {
  return useFavoriteStore(
    (state) => state.favoriteStates[favKey(mediaType, mediaId)] ?? false
  );
}

export default useFavoriteStore;
