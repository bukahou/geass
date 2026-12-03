"use client";

/**
 * 一排专辑 (带段头、左右翻): 音乐页的「最新专辑」「某某的专辑」、专辑页的「同一歌手」、歌手页的「专辑」。
 *
 * ⭐ 三态都在这一排里: 加载 = 同形的占位; 失败 = 只在这一排说、只重试这一排; 一张都没有 = 整排不出现 (不留空标题)。
 * ⭐ 「N 张」只在拿到的就是全部 (没有下一页) 时才写, ⛔ 不把已加载的张数当总数。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaCardPage } from "@/api/v2/generated/model";
import { MediaCardTile, SectionFailure, SectionSkeleton, Shelf, ShelfRow, useSection } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { cardSubtitleParts } from "@/components/video/cardSubtitle";

interface AlbumShelfProps {
  title: ReactNode;
  /** 段头的一句说明; 给函数时按取到的结果写 (complete = 没有下一页) */
  sub?: ReactNode | ((items: MediaCard[], complete: boolean) => ReactNode);
  more?: { label: string; href: string };
  first?: boolean;
  load: () => Promise<MediaCardPage | MediaCard[]>;
  /** 换了这个值就重取 (如歌手名) */
  reloadKey?: number;
}

export function AlbumShelf({ title, sub, more, first, load, reloadKey = 0 }: AlbumShelfProps) {
  const { state, reload } = useSection(async () => {
    const r = await load();
    return Array.isArray(r) ? { items: r, complete: false } : { items: r?.items ?? [], complete: !r?.nextCursor };
  }, reloadKey);
  if (state.status === "loaded" && state.data.items.length === 0) return null;
  const subText = typeof sub === "function" ? (state.status === "loaded" ? sub(state.data.items, state.data.complete) : undefined) : sub;
  return (
    <ShelfRow title={title} sub={subText} more={more} first={first}>
      {state.status === "loading" && <SectionSkeleton mediaType="album" count={9} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && <AlbumRail items={state.data.items} label={typeof title === "string" ? title : undefined} />}
    </ShelfRow>
  );
}

/** 一条专辑货架 (不带段头): 方封面 + 专辑名 + 「歌手 · 年份」 */
export function AlbumRail({ items, label }: { items: MediaCard[]; label?: string }) {
  const tb = useTranslations("browse");
  return (
    <Shelf
      items={items}
      mediaType="album"
      itemKey={(c) => c.mediaId}
      label={label}
      renderItem={(c) => (
        <Link href={workHref(c.mediaType, c.mediaId)}>
          <MediaCardTile card={c} subtitle={cardSubtitleParts(c, tb)} />
        </Link>
      )}
    />
  );
}
