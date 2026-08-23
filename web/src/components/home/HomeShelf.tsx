"use client";

/**
 * 首页横滑内容架: 标题 + "更多"链接 + 横向滚动卡片列。
 * 数据由页面用 mediaResources[x].fetchPage 取, 本组件纯渲染。
 */
import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { MediaCard, type CardLayout } from "@/components/ui";
import type { BaseMediaInfo } from "@/types/media";

interface HomeShelfProps {
  title: string;
  moreHref: string;
  moreLabel: string;
  layout?: CardLayout;
  items: BaseMediaInfo[];
  onItemClick: (item: BaseMediaInfo) => void;
}

export function HomeShelf({ title, moreHref, moreLabel, layout = "poster", items, onItemClick }: HomeShelfProps) {
  if (items.length === 0) return null;

  return (
    <section className="space-y-3">
      <div className="flex items-center justify-between">
        <h2 className="text-lg font-semibold text-white">{title}</h2>
        <Link
          href={moreHref}
          className="flex items-center gap-0.5 text-sm text-neutral-400 hover:text-violet-400 transition-colors"
        >
          {moreLabel}
          <ChevronRight className="w-4 h-4" />
        </Link>
      </div>

      <div className="flex gap-4 overflow-x-auto pb-2 scrollbar-none">
        {items.map((item) => (
          <div key={item.id} className={`shrink-0 ${layout === "landscape" || layout === "wide" ? "w-64" : "w-36 sm:w-40"}`}>
            <MediaCard item={item} layout={layout} onClick={() => onItemClick(item)} />
          </div>
        ))}
      </div>
    </section>
  );
}
