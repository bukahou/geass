/**
 * ========================================
 * 全局搜索覆盖层状态 (Zustand)
 * ========================================
 * 搜索是全局能力不绑路由 (独立 /search 页已下线):
 * 桌面顶栏搜索框 / 移动底部 tab「检索」都通过这里打开同一个覆盖层。
 */
import { create } from "zustand";

interface SearchOverlayState {
  isOpen: boolean;
  /** 打开时预填的关键词 (桌面顶栏回车带入; 空串 = 空白搜索态) */
  initialKeyword: string;
  openSearch: (keyword?: string) => void;
  closeSearch: () => void;
}

export const useSearchOverlayStore = create<SearchOverlayState>((set) => ({
  isOpen: false,
  initialKeyword: "",
  openSearch: (keyword = "") => set({ isOpen: true, initialKeyword: keyword }),
  closeSearch: () => set({ isOpen: false }),
}));
