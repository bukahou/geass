"use client";

/**
 * 隐私遮罩遮没遮着 —— 遮罩本身 (PrivacyVeil) 与左边栏 / 顶栏的「遮住内容」按钮共用这一份。
 * ⭐ 遮着的时候, 遮罩盖不到的地方 (顶栏、播放条、搜索面板、大图) 也不能出现私密作品的名字、作者、系列、封面: 都看 useVeiled。
 * ⭐ 首帧总是遮着的 (服务端读不到「最后看到的时刻」), 误差方向是安全的; 何时自动显示见 PrivacyVeil。
 */
import { usePathname } from "next/navigation";
import { create } from "zustand";

interface VeilState {
  revealed: boolean;
  setRevealed: (revealed: boolean) => void;
  /** 「遮住内容」: 立刻遮上并回到页顶, 正在放的视频停下 (音声不停: 播放条上只写「音声」) */
  cover: () => void;
}

export const useVeil = create<VeilState>((set) => ({
  revealed: false,
  setRevealed: (revealed) => set({ revealed }),
  cover: () => {
    set({ revealed: false });
    window.scrollTo({ top: 0 });
    stopVideos();
  },
}));

/**
 * 停下页面上的视频, 收起画中画小窗: 声音遮不住, 小窗在页面外面也遮不到。
 * ⚠️ 只在点「遮住内容」时做; 离开太久自动遮上的不停 —— 人不一定走开了, 可能正用小窗看着。
 */
function stopVideos() {
  document.querySelectorAll("video").forEach((v) => v.pause());
  if (document.pictureInPictureElement) document.exitPictureInPicture().catch(() => {});
}

/** 这一页是不是私密区、而且正遮着 (私密区之外没有遮罩, 总是 false) */
export function useVeiled(): boolean {
  const inPrivate = usePathname().startsWith("/private");
  return useVeil((st) => !st.revealed) && inPrivate;
}
