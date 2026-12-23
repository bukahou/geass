"use client";

/**
 * 私密作品的标题和封面显不显示 —— 默认隐藏, 只在当前标签页里记住 (sessionStorage)。
 * ⭐ 这是防旁人看见的显示开关, 不是权限: 能进后台的人本来就能看全部。
 */
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";

interface PrivateDisplay {
  shown: boolean;
  toggle: () => void;
}

export const usePrivateDisplay = create<PrivateDisplay>()(
  persist((set) => ({ shown: false, toggle: () => set((st) => ({ shown: !st.shown })) }), {
    name: "geass-admin-private",
    storage: createJSONStorage(() => sessionStorage),
    partialize: (st) => ({ shown: st.shown }),
  }),
);
