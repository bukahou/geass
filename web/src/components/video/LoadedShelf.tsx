"use client";

/**
 * 自己取数的一整段 (段头 + 片架): 加载时出与真卡同形的占位, 失败只在这一段说、只重试这一段,
 * 取回来是空的就整段不出现 (⛔ 不留一个空标题)。
 *
 * ⭐ 段里画什么由 render 决定 (缺省是一条片架; 名次片架等传自己的); 段头的字可以依赖取回来的数据 (head)。
 */
import type { ReactNode } from "react";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { SectionFailure, ShelfRow, useSection, type Seed } from "@/components/desk";
import type { CardShape } from "@/components/browse/domain";
import { CardRail, RailSkeleton } from "./CardRail";

type RowHead = { title: ReactNode; sub?: ReactNode; more?: { label: string; href: string }; dot?: string };

interface LoadedShelfProps<T> {
  /** 段头; 给函数时等数据到了再定 (加载中用 loadingHead) */
  head: RowHead | ((data: T) => RowHead);
  loadingHead?: RowHead;
  load: () => Promise<T>;
  /** 网页里已经带着的这一段 */
  seed?: Seed<T>;
  /** 取回来的东西里有几张卡 (判断空不空) */
  cardsOf: (data: T) => MediaCard[];
  mediaType: MediaType;
  shape?: CardShape;
  first?: boolean;
  render?: (cards: MediaCard[]) => ReactNode;
  /** 内容不是横向片架 (一行铺满的几张) 时不出翻页钮 */
  noArrows?: boolean;
}

export function LoadedShelf<T>({ head, loadingHead, load, seed, cardsOf, mediaType, shape = "poster", first, render, noArrows }: LoadedShelfProps<T>) {
  const { state, reload } = useSection(load, 0, seed);
  const data = state.status === "loaded" ? state.data : null;
  const cards = data ? cardsOf(data) : [];
  if (data && cards.length === 0) return null;
  const h = typeof head === "function" ? (data ? head(data) : loadingHead) : head;
  if (!h) return null;
  return (
    <ShelfRow title={h.title} sub={h.sub} more={h.more} dot={h.dot} first={first} noArrows={noArrows || !data}>
      {state.status === "loading" && <RailSkeleton mediaType={mediaType} shape={shape} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {data && (render ? render(cards) : <CardRail cards={cards} mediaType={mediaType} shape={shape} />)}
    </ShelfRow>
  );
}

/** 最常见的: 取一页卡片 */
export const itemsOf = (page: { items: MediaCard[] } | null | undefined): MediaCard[] => page?.items ?? [];
