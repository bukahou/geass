"use client";

/**
 * 无限滚动的卡片列表 —— 游标翻页, 滚到底自动取下一页。
 *
 * ⚠️ 翻页条件是【服务端给了 nextCursor】, ⛔ 不是"这一页拿满了":
 *   混排端点的判据在服务端 (各类是否见底), 前端不重复判断。
 * ⚠️ 同一时刻只允许一次在飞的请求 —— 哨兵元素可能连续触发多次进入视口,
 *   不挡的话会用同一个游标请求两次, 同一页的卡片就出现两遍。
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { MediaCard, MediaCardPage, MissingPart } from "@/api/v2/generated/model";
import type { Refilled } from "./MissingNote";
import { gapsOf, replacePage, type LoadedPage } from "./loadedPages";

export type LoadPage = (cursor?: string) => Promise<MediaCardPage>;

/** 任意一页的形状: 这一页的项 + 下一页的游标 (没有更多时缺省) + 这一页没取到的 */
export type CursorPage<T> = { items: T[]; nextCursor?: string; missing?: MissingPart[] };

interface InfiniteState<T> {
  pages: LoadedPage<T>[];
  status: "loading" | "idle" | "failed" | "done";
}

/** 卡片列表 (MediaCardPage) —— useInfinitePages 的常用形 */
export function useInfiniteCards(loadPage: LoadPage) {
  return useInfinitePages<MediaCard>(loadPage);
}

/** 通用版: 一页是什么项都行, 翻页规则同上 (以服务端的 nextCursor 为准、同一时刻只有一次在飞的请求) */
export function useInfinitePages<T>(loadPage: (cursor?: string) => Promise<CursorPage<T>>) {
  const [state, setState] = useState<InfiniteState<T>>({ pages: [], status: "loading" });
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
      const at = cursor.current;
      const page = await load.current(at);
      cursor.current = page?.nextCursor ?? undefined;
      setState((s) => ({
        pages: [...s.pages, { cursor: at, items: page?.items ?? [], missing: page?.missing }],
        status: cursor.current ? "idle" : "done",
      }));
    } catch {
      // ⭐ 失败不清空已有的项, 只在底部给一个重试 —— 翻到第 5 页出错不该让前 4 页消失
      setState((s) => ({ ...s, status: "failed" }));
    } finally {
      inFlight.current = false;
    }
  }, []);

  useEffect(() => {
    fetchNext();
  }, [fetchNext]);

  // 只重取第 index 页 (它有没取到的), 已经加载的别的页与滚动位置都不动; 失败时原样留着
  const refillPage = useCallback(async (index: number, at: string | undefined): Promise<Refilled> => {
    try {
      const page = await load.current(at);
      setState((s) => ({ ...s, pages: replacePage(s.pages, index, { cursor: at, items: page?.items ?? [], missing: page?.missing }) }));
      return page;
    } catch {
      return null;
    }
  }, []);

  const { pages, status } = state;
  const items = useMemo(() => pages.flatMap((p) => p.items), [pages]);
  /** 有没取到的那几页: 提示放在第 at 项之前, refill 只重取那一页 */
  const gaps = useMemo(() => gapsOf(pages).map((g) => ({ ...g, refill: () => refillPage(g.page, pages[g.page].cursor) })), [pages, refillPage]);
  return { items, status, gaps, fetchNext };
}
