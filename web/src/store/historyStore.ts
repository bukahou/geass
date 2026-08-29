/**
 * ========================================
 * History Store (Zustand)
 * ========================================
 * 播放历史状态管理，支持进度记录和恢复
 */
import { create } from "zustand";
import { toUserMessage } from "@/api/core/error";
import {
  recordPlay,
  updateProgress,
  getProgress,
  getAnimeEpisodeProgress,
  deleteHistory,
  clearHistory,
  type History,
} from "@/api/history";
import type { MediaType } from "@/api/favorites";
import { useAuthStore } from "./authStore";

// 检查是否已登录
function isAuthenticated(): boolean {
  return useAuthStore.getState().isAuthenticated;
}

// ========== Types ==========

interface ProgressInfo {
  watchDuration: number;
  totalDuration: number;
  progressPercent: number;
  isCompleted: boolean;
  episode?: number;
}

interface HistoryState {
  // 状态: `${mediaType}-${mediaId}` -> ProgressInfo
  progressMap: Map<string, ProgressInfo>;
  isLoading: boolean;
  error: string | null;

  // 方法
  getProgressKey: (mediaType: MediaType, mediaId: number, episode?: number) => string;
  getLocalProgress: (mediaType: MediaType, mediaId: number, episode?: number) => ProgressInfo | null;
  recordPlayStart: (mediaType: MediaType, mediaId: number, episode?: number) => Promise<void>;
  saveProgress: (
    mediaType: MediaType,
    mediaId: number,
    watchDuration: number,
    totalDuration: number,
    episode?: number
  ) => Promise<void>;
  fetchProgress: (mediaType: MediaType, mediaId: number, episode?: number) => Promise<ProgressInfo | null>;
  removeHistory: (mediaType: MediaType, mediaId: number) => Promise<void>;
  clearAllHistory: () => Promise<void>;
  setLocalProgress: (
    mediaType: MediaType,
    mediaId: number,
    progress: ProgressInfo,
    episode?: number
  ) => void;
}

// ========== Constants ==========

const PROGRESS_SAVE_INTERVAL = 10; // 每10秒保存一次进度

// ========== Store ==========

export const useHistoryStore = create<HistoryState>()((set, get) => ({
  // 初始状态
  progressMap: new Map(),
  isLoading: false,
  error: null,

  // 生成进度 key
  getProgressKey: (mediaType, mediaId, episode) => {
    return episode ? `${mediaType}-${mediaId}-${episode}` : `${mediaType}-${mediaId}`;
  },

  // 获取本地进度
  getLocalProgress: (mediaType, mediaId, episode) => {
    const key = get().getProgressKey(mediaType, mediaId, episode);
    return get().progressMap.get(key) || null;
  },

  // 记录播放开始
  recordPlayStart: async (mediaType, mediaId, episode) => {
    // 未登录时跳过
    if (!isAuthenticated()) return;
    try {
      await recordPlay({ mediaType, mediaId, episode });
    } catch (error) {
      console.error("Record play start failed:", error);
    }
  },

  // 保存播放进度
  saveProgress: async (mediaType, mediaId, watchDuration, totalDuration, episode) => {
    const progressPercent = totalDuration > 0 ? Math.round((watchDuration / totalDuration) * 100) : 0;
    const isCompleted = progressPercent >= 90; // 90% 视为完成

    // 更新本地状态 (无论是否登录都保存)
    const key = get().getProgressKey(mediaType, mediaId, episode);
    set((state) => {
      const newMap = new Map(state.progressMap);
      newMap.set(key, {
        watchDuration,
        totalDuration,
        progressPercent,
        isCompleted,
        episode,
      });
      return { progressMap: newMap };
    });

    // 未登录时跳过服务器保存
    if (!isAuthenticated()) return;

    // 异步保存到服务器
    try {
      await updateProgress({
        mediaType,
        mediaId,
        episode,
        watchDuration: Math.round(watchDuration),
        totalDuration: Math.round(totalDuration),
      });
    } catch (error) {
      console.error("Save progress failed:", error);
    }
  },

  // 获取服务器进度
  fetchProgress: async (mediaType, mediaId, episode) => {
    // 未登录时跳过服务器请求，返回本地进度
    if (!isAuthenticated()) {
      return get().getLocalProgress(mediaType, mediaId, episode);
    }

    try {
      // 新 BFF 返回裸 HistoryItem (无记录时为零值, id=0)
      const item =
        mediaType === "anime" && episode
          ? await getAnimeEpisodeProgress({ animeId: mediaId, episode })
          : await getProgress({ mediaType, mediaId });

      if (item && item.id) {
        const progress: ProgressInfo = {
          watchDuration: item.watchDuration ?? 0,
          totalDuration: item.totalDuration ?? 0,
          progressPercent: item.progressPercent,
          isCompleted: item.isCompleted,
          episode: item.episode,
        };

        const key = get().getProgressKey(mediaType, mediaId, episode);
        set((state) => {
          const newMap = new Map(state.progressMap);
          newMap.set(key, progress);
          return { progressMap: newMap };
        });

        return progress;
      }

      return null;
    } catch (error) {
      console.error("Fetch progress failed:", error);
      return null;
    }
  },

  // 删除单条历史
  removeHistory: async (mediaType, mediaId) => {
    // 未登录时只清除本地进度
    if (!isAuthenticated()) {
      set((state) => {
        const newMap = new Map(state.progressMap);
        for (const key of newMap.keys()) {
          if (key.startsWith(`${mediaType}-${mediaId}`)) {
            newMap.delete(key);
          }
        }
        return { progressMap: newMap };
      });
      return;
    }

    set({ isLoading: true, error: null });
    try {
      await deleteHistory({ mediaType, mediaId });
      // 清除本地相关进度 (delete 后端暂为 stub, 本地仍清理)
      set((state) => {
        const newMap = new Map(state.progressMap);
        for (const key of newMap.keys()) {
          if (key.startsWith(`${mediaType}-${mediaId}`)) {
            newMap.delete(key);
          }
        }
        return { progressMap: newMap, isLoading: false };
      });
    } catch (error) {
      const message = toUserMessage(error, "删除失败");
      set({ error: message, isLoading: false });
      throw error;
    }
  },

  // 清除所有历史
  clearAllHistory: async () => {
    // 未登录时只清除本地进度
    if (!isAuthenticated()) {
      set({ progressMap: new Map() });
      return;
    }

    set({ isLoading: true, error: null });
    try {
      await clearHistory();
      set({ progressMap: new Map(), isLoading: false });
    } catch (error) {
      const message = toUserMessage(error, "清除失败");
      set({ error: message, isLoading: false });
      throw error;
    }
  },

  // 设置本地进度 (不发送到服务器)
  setLocalProgress: (mediaType, mediaId, progress, episode) => {
    const key = get().getProgressKey(mediaType, mediaId, episode);
    set((state) => {
      const newMap = new Map(state.progressMap);
      newMap.set(key, progress);
      return { progressMap: newMap };
    });
  },
}));

// ========== Hooks ==========

/**
 * 便捷 Hook: 获取播放进度百分比
 */
export function usePlayProgress(
  mediaType: MediaType,
  mediaId: number,
  episode?: number
): number {
  return useHistoryStore((state) => {
    const progress = state.getLocalProgress(mediaType, mediaId, episode);
    return progress?.progressPercent || 0;
  });
}

export default useHistoryStore;
