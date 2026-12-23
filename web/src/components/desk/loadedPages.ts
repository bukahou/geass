/**
 * 滚动加载的列表已经取到的各页 —— 纯函数, 取数见 useInfiniteCards。
 *
 * ⭐ 按页存而不是摊平: 某一页有没取到的作品时要能只重取那一页, 别的页不动。
 */
import type { MissingPart } from "@/api/v2/generated/model";

/** cursor = 取这一页用的游标 (第一页没有) */
export interface LoadedPage<T> {
  cursor?: string;
  items: T[];
  missing?: MissingPart[];
}

/** 第 page 页有没取到的; at = 这一页在整张列表里从第几项开始 (提示放在这一项之前) */
export interface PageGap {
  page: number;
  at: number;
  missing: MissingPart[];
}

export function gapsOf<T>(pages: LoadedPage<T>[]): PageGap[] {
  const out: PageGap[] = [];
  let at = 0;
  pages.forEach((p, page) => {
    if (p.missing?.length) out.push({ page, at, missing: p.missing });
    at += p.items.length;
  });
  return out;
}

function workKey(x: unknown): string | undefined {
  const { mediaType, mediaId } = x as { mediaType?: string; mediaId?: number };
  return mediaId === undefined ? undefined : `${mediaType}-${mediaId}`;
}

/** 换掉第 index 页。⚠️ 游标是位置: 两次取数之间列表变过的话, 同一部可能已经在别的页里 —— 那几部不重复放。 */
export function replacePage<T>(pages: LoadedPage<T>[], index: number, page: LoadedPage<T>): LoadedPage<T>[] {
  const elsewhere = new Set(pages.flatMap((p, i) => (i === index ? [] : p.items.map(workKey))).filter(Boolean));
  const items = page.items.filter((x) => !elsewhere.has(workKey(x)));
  return pages.map((p, i) => (i === index ? { ...page, items } : p));
}
