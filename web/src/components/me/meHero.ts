"use client";

/**
 * 「我的」各页头部上由页面决定的几样: 数量、一句说明、底图来自哪部作品 (以及片单详情换掉的小标签与标题)。
 *
 * ⭐ 头部本身挂在布局里 (MeLayout / 私密的「我的私密」), 切页签时不重建; 这几样只有页面拿得到数据,
 *   所以由页面声明 —— 与 shell/chrome.ts 的 useCrumbs 同一个做法: 挂载时声明, 卸载时清掉。
 * ⭐ 底图取「这一页最靠前的那部作品」: 页面拿到第一批数据后把那一张卡交上来; 没有就是近黑 + 强调色的光。
 * ⚠️ 数量只放后端给的真数 (或翻完全部页之后的张数), ⛔ 不放「已加载几条」这种不准的数。
 */
import { useEffect } from "react";
import { create } from "zustand";
import type { MediaCard } from "@/api/v2/generated/model";

export interface MeHeroInfo {
  /** 标题后面的小字, 如「7 部」 */
  count?: string;
  sub?: string;
  feature?: MediaCard | null;
  /** 换掉缺省的页名 (片单详情 = 片单名) */
  title?: string;
  /** 换掉缺省的小标签 (片单详情 = 「我的 · 片单」) */
  eyebrow?: string;
  /** 整屏的页面 (片单不存在时的 404): 布局不画头部与内容容器 */
  hidden?: boolean;
}

export const useMeHeroStore = create<{ info: MeHeroInfo; set: (info: MeHeroInfo) => void }>((set) => ({
  info: {},
  set: (info) => set({ info }),
}));

/** 声明这一页头部上的几样。⚠️ 传进来的对象每次渲染都是新的, 按内容比较 */
export function useMeHero(info: MeHeroInfo) {
  const set = useMeHeroStore((st) => st.set);
  const f = info.feature;
  const key = [info.count, info.sub, info.title, info.eyebrow, info.hidden, f ? `${f.mediaType}-${f.mediaId}` : ""].join("\u0001");
  useEffect(() => {
    set(info);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 按内容 (key) 比较
  }, [key, set]);
  // 离开这一页时清掉, 下一页不会短暂地顶着上一页的数量与底图
  useEffect(() => () => set({}), [set]);
}
