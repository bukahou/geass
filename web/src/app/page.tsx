"use client";

/**
 * 首页 — 内容聚合页 (对齐 iOS 内容型首页, 替代旧"静态分类链接卡")。
 * Hero 轮播 + 继续观看 + 各分类"最新"横滑架 (成人架仅 role>=2 可见)。
 */
import { useEffect, useState } from "react";
import { useLocale } from "next-intl";
import { HeroBanner } from "@/components/media/HeroBanner";
import { HomeShelf } from "@/components/home/HomeShelf";
import { ContinueWatchingShelf } from "@/components/home/ContinueWatchingShelf";
import { MediaDetailModal } from "@/components/media";
import { mediaResources } from "@/config/mediaResources";
import { useMediaDetailPlayback } from "@/hooks/useMediaDetailPlayback";
import { useHasRole } from "@/store/authStore";
import type { MediaResourceConfig, MediaListQuery } from "@/config/mediaResourceTypes";
import type { BaseMediaInfo } from "@/types/media";

const SHELF_SIZE = 12;
const latestQuery: MediaListQuery = { sort: "release", keyword: "", tagId: null, extra: {} };

/** 首页 hero 混合公开分类的 banner */
const heroImages = [
  "/banners/anime-01.webp",
  "/banners/drama-02.webp",
  "/banners/anime-03.webp",
  "/banners/drama-04.webp",
  "/banners/anime-05.webp",
];

interface ShelfDef {
  config: MediaResourceConfig;
  route: string;
  adult: boolean;
}

const SHELVES: ShelfDef[] = [
  { config: mediaResources.anime, route: "/anime", adult: false },
  { config: mediaResources.drama, route: "/drama", adult: false },
  { config: mediaResources.av, route: "/av", adult: true },
  { config: mediaResources.threed, route: "/3d", adult: true },
  { config: mediaResources.clip, route: "/clip", adult: true },
];

export default function HomePage() {
  const locale = useLocale();
  const zh = locale === "zh";
  const hasAdultAccess = useHasRole(2);

  const [shelfItems, setShelfItems] = useState<Record<string, BaseMediaInfo[]>>({});
  const detail = useMediaDetailPlayback();

  const visibleShelves = SHELVES.filter((s) => !s.adult || hasAdultAccess);

  // 各架并发取"最新"一页
  useEffect(() => {
    let cancelled = false;
    for (const shelf of SHELVES) {
      if (shelf.adult && !hasAdultAccess) continue;
      shelf.config
        .fetchPage(latestQuery, 1, SHELF_SIZE)
        .then((items) => {
          if (!cancelled) {
            setShelfItems((prev) => ({ ...prev, [shelf.config.key]: items }));
          }
        })
        .catch(console.error);
    }
    return () => {
      cancelled = true;
    };
  }, [hasAdultAccess]);

  return (
    <div className="min-h-screen bg-neutral-950 text-white">
      <HeroBanner images={heroImages} title="Geass" />

      <div className="max-w-7xl mx-auto px-4 pb-16 pt-6 space-y-10">
        <ContinueWatchingShelf />

        {visibleShelves.map((shelf) => (
          <HomeShelf
            key={shelf.config.key}
            title={`${zh ? "最新" : "最新"} · ${zh ? shelf.config.titleZh : shelf.config.titleJa}`}
            moreHref={shelf.route}
            moreLabel={zh ? "更多" : "もっと見る"}
            layout={shelf.config.cardLayout}
            items={shelfItems[shelf.config.key] ?? []}
            onItemClick={(item) => detail.openDetail(shelf.config, item.id)}
          />
        ))}
      </div>

      <MediaDetailModal
        item={detail.selectedItem}
        isOpen={detail.isDetailOpen}
        onClose={detail.closeDetail}
        onPlay={detail.handlePlay}
      />
    </div>
  );
}
