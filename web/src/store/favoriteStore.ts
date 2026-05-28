/**
 * ========================================
 * Favorite Store (Zustand)
 * ========================================
 * 收藏状态管理，支持本地缓存和批量检查
 */
import { create } from "zustand";
import {
  toggleFavorite,
  batchCheckFavorites,
  type MediaType,
} from "@/api/favorites";

// ========== Types ==========

interface FavoriteState {
  // 状态: mediaType -> Set of mediaIds
  favoriteMap: Map<MediaType, Set<number>>;
  isLoading: boolean;
  error: string | null;

  // 方法
  isFavorited: (mediaType: MediaType, mediaId: number) => boolean;
  toggle: (mediaType: MediaType, mediaId: number) => Promise<boolean>;
  batchCheck: (mediaType: MediaType, mediaIds: number[]) => Promise<void>;
  setFavorited: (mediaType: MediaType, mediaId: number, favorited: boolean) => void;
  clearAll: () => void;
}

// ========== Store ==========

export const useFavoriteStore = create<FavoriteState>()((set, get) => ({
  // 初始状态
  favoriteMap: new Map(),
  isLoading: false,
  error: null,

  // 检查是否已收藏
  isFavorited: (mediaType, mediaId) => {
    const typeSet = get().favoriteMap.get(mediaType);
    return typeSet?.has(mediaId) ?? false;
  },

  // 切换收藏状态
  toggle: async (mediaType, mediaId) => {
    set({ isLoading: true, error: null });

    try {
      // 新 BFF 返回裸 FavoriteStatus {isFavorited, status}
      const status = await toggleFavorite({ mediaType, mediaId });
      const isFavorited = status.isFavorited;

      set((state) => {
        const newMap = new Map(state.favoriteMap);
        const typeSet = new Set(newMap.get(mediaType) || []);

        if (isFavorited) {
          typeSet.add(mediaId);
        } else {
          typeSet.delete(mediaId);
        }

        newMap.set(mediaType, typeSet);
        return { favoriteMap: newMap, isLoading: false };
      });

      return isFavorited;
    } catch (error) {
      const message = error instanceof Error ? error.message : "操作失败";
      set({ error: message, isLoading: false });
      throw error;
    }
  },

  // 批量检查收藏状态
  batchCheck: async (mediaType, mediaIds) => {
    if (mediaIds.length === 0) return;

    try {
      // 新 BFF 返回裸 BatchCheckResult {favoritedIds}
      const { favoritedIds } = await batchCheckFavorites({ mediaType, mediaIds });

      set((state) => {
        const newMap = new Map(state.favoriteMap);
        const typeSet = new Set(newMap.get(mediaType) || []);
        favoritedIds.forEach((id) => typeSet.add(id));
        newMap.set(mediaType, typeSet);
        return { favoriteMap: newMap };
      });
    } catch (error) {
      console.error("Batch check favorites failed:", error);
    }
  },

  // 设置单个收藏状态 (本地)
  setFavorited: (mediaType, mediaId, favorited) => {
    set((state) => {
      const newMap = new Map(state.favoriteMap);
      const typeSet = new Set(newMap.get(mediaType) || []);

      if (favorited) {
        typeSet.add(mediaId);
      } else {
        typeSet.delete(mediaId);
      }

      newMap.set(mediaType, typeSet);
      return { favoriteMap: newMap };
    });
  },

  // 清空所有收藏状态
  clearAll: () => {
    set({ favoriteMap: new Map(), error: null });
  },
}));

// ========== Hooks ==========

/**
 * 便捷 Hook: 检查单个媒体是否已收藏
 */
export function useIsFavorited(mediaType: MediaType, mediaId: number): boolean {
  return useFavoriteStore((state) => state.isFavorited(mediaType, mediaId));
}

export default useFavoriteStore;
