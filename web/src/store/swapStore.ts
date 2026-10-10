/**
 * 「换一换」浮动按钮是否出现 —— 由支持它的页面 (首页 / 私密首页) 挂载时登记、卸载时撤销。
 *
 * ⚠️ 不用"页面广播一次事件"的写法: 页面的 effect 比外壳里的浮动按钮先跑,
 *   广播时按钮还没开始听, 而且按钮随后的"切页重置"会把它覆盖 (2026-10-10 dev 实测按钮不出现)。
 *   登记成状态就与先后无关。
 */
import { create } from "zustand";

interface SwapState {
  owners: number;
  register: () => () => void;
}

export const useSwapStore = create<SwapState>((set) => ({
  owners: 0,
  register: () => {
    set((s) => ({ owners: s.owners + 1 }));
    return () => set((s) => ({ owners: Math.max(0, s.owners - 1) }));
  },
}));
