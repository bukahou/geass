"use client";

/**
 * 无限滚动的卡片列表 —— 游标翻页, 滚到底自动取下一页。
 *
 * ⚠️ 翻页条件是【服务端给了 nextCursor】, ⛔ 不是"这一页拿满了":
 *   混排端点的判据在服务端 (各类是否见底), 前端不重复判断。
 * ⚠️ 同一时刻只允许一次在飞的请求 —— 哨兵元素可能连续触发多次进入视口,
 *   不挡的话会用同一个游标请求两次, 同一页的卡片就出现两遍。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import type { MediaCard, MediaCardPage } from "@/api/v2/generated/model";

export type LoadPage = (cursor?: string) => Promise<MediaCardPage>;

interface InfiniteState {
  items: MediaCard[];
  status: "loading" | "idle" | "failed" | "done";
}

export function useInfiniteCards(loadPage: LoadPage) {
  const [state, setState] = useState<InfiniteState>({ items: [], status: "loading" });
  const cursor = useRef<string | undefined>(undefined);
  const inFlight = useRef(false);
  // ⚠️ 用 ref 持有最新的 loadPage: 调用方每次渲染都传新函数, 放进依赖会反复重置列表。
  //   列表的重置由调用方换 key 触发 (筛选条件变了 = 整个组件重建)。
  const load = useRef(loadPage);
  load.current = loadPage;

  const fetchNext = useCallback(async () => {
    if (inFlight.current) return;
    inFlight.current = true;
    setState((s) => ({ ...s, status: "loading" }));
    try {
      const page = await load.current(cursor.current);
      cursor.current = page?.nextCursor ?? undefined;
      setState((s) => ({
        items: [...s.items, ...(page?.items ?? [])],
        status: cursor.current ? "idle" : "done",
      }));
    } catch {
      // ⭐ 失败不清空已有的卡片, 只在底部给一个重试 —— 翻到第 5 页出错不该让前 4 页消失
      setState((s) => ({ ...s, status: "failed" }));
    } finally {
      inFlight.current = false;
    }
  }, []);

  useEffect(() => {
    fetchNext();
  }, [fetchNext]);

  return { ...state, fetchNext };
}
