"use client";

/**
 * 外壳上由页面决定的两件事: 顶栏左边的「现在在哪」, 以及要不要页脚。
 *
 * ⭐ 页面挂载时声明, 卸载时清掉 —— 不靠外壳按路径猜 (作品名之类只有页面拿得到)。
 * ⚠️ 声明是渲染之后的副作用: 首帧顶栏是空的「现在在哪」, 下一帧才有字。它只是导航提示, 晚一帧可以接受。
 */
import { useEffect } from "react";
import { create } from "zustand";

export interface Crumb {
  label: string;
  /** 最后一项 (当前页) 不带链接 */
  href?: string;
}

interface ChromeState {
  crumbs: Crumb[];
  /** 整屏的页面 (登录、找不到) 不要页脚 */
  bare: boolean;
  set: (patch: Partial<Pick<ChromeState, "crumbs" | "bare">>) => void;
}

export const useChrome = create<ChromeState>((set) => ({
  crumbs: [],
  bare: false,
  set: (patch) => set(patch),
}));

/** 声明顶栏的「现在在哪」。⚠️ 传进来的数组每次渲染都是新的, 按内容比较, 不按引用 */
export function useCrumbs(crumbs: Crumb[]) {
  const set = useChrome((st) => st.set);
  const key = crumbs.map((c) => `${c.label}\u0000${c.href ?? ""}`).join("\u0001");
  useEffect(() => {
    set({ crumbs });
    return () => set({ crumbs: [] });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 按内容 (key) 比较
  }, [key, set]);
}

/** 整屏页面: 不要页脚 */
export function useBarePage() {
  const set = useChrome((st) => st.set);
  useEffect(() => {
    set({ bare: true });
    return () => set({ bare: false });
  }, [set]);
}
