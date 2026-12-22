"use client";

/**
 * 作品、标签在后台里显示什么名字 —— 私密的按顶栏开关隐藏, 只给编号。
 * ⭐ 凡是显示作品名的地方 (列表、侧板、读屏文字) 都从这里取, ⛔ 不在组件里直接写 title。
 */
import { usePrivateDisplay } from "./shell/privateDisplay";

export const hiddenName = (id: number) => `已隐藏 · #${id}`;

/** 给「是不是私密的」, 回答「现在要不要隐藏」 */
export function useHidden(): (isPrivate: boolean) => boolean {
  const shown = usePrivateDisplay((st) => st.shown);
  return (isPrivate) => isPrivate && !shown;
}
