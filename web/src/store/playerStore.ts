/**
 * ========================================
 * Player Store (Zustand)
 * ========================================
 * 一次播放会话的剧集 URL 表 (集号 → 完整可播放 URL)。
 *
 * 背景: 新后端 BFF 每集 URL 由服务端拼好 (无 folder 规律), player 切集时靠这张表查 URL。
 * 资源未迁移到新 BFF 时不写入本 store → player 回退到旧的 folder+format 拼接逻辑, 互不影响。
 */
import { create } from "zustand";

interface PlayerState {
  // 集号 → 完整 URL
  episodeUrls: Map<number, string>;
  setEpisodeUrls: (urls: Map<number, string>) => void;
  getEpisodeUrl: (num: number) => string | undefined;
  clear: () => void;
}

export const usePlayerStore = create<PlayerState>()((set, get) => ({
  episodeUrls: new Map(),
  setEpisodeUrls: (urls) => set({ episodeUrls: urls }),
  getEpisodeUrl: (num) => get().episodeUrls.get(num),
  clear: () => set({ episodeUrls: new Map() }),
}));
