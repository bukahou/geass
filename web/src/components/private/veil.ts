"use client";

/**
 * 隐私遮罩遮没遮着 —— 遮罩本身 (PrivacyVeil) 与左边栏 / 顶栏的「遮住内容」按钮共用这一份。
 * ⭐ 首帧总是遮着的 (服务端读不到「最后看到的时刻」), 误差方向是安全的; 何时自动显示见 PrivacyVeil。
 */
import { create } from "zustand";

interface VeilState {
  revealed: boolean;
  setRevealed: (revealed: boolean) => void;
  /** 「遮住内容」: 立刻遮上并回到页顶 */
  cover: () => void;
}

export const useVeil = create<VeilState>((set) => ({
  revealed: false,
  setRevealed: (revealed) => set({ revealed }),
  cover: () => {
    set({ revealed: false });
    window.scrollTo({ top: 0 });
  },
}));
