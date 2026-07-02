"use client";

/**
 * 首页 — 内容聚合页 (对齐 iOS 内容型首页, 替代旧"静态分类链接卡")。
 * Hero 轮播 + 继续观看 + 各分类"最新"横滑架 (成人架仅 role>=2 可见)。
 */
import { useEffect, useState } from "react";
import { useLocale } from "next-intl";
import { HeroShowcase, type HeroSlide } from "@/components/home/HeroShowcase";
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

/** 首页 Hero slides: 每张对应一个分类 (腾讯式缩略图切换, CTA 跳分类页) */
const heroSlidesZh: HeroSlide[] = [
  { image: "/banners/anime-01.webp", title: "动漫", subtitle: "最新番剧, 持续更新", href: "/anime", ctaLabel: "开始探索" },
  { image: "/banners/drama-02.webp", title: "影视剧", subtitle: "精选电视剧与电影", href: "/drama", ctaLabel: "开始探索" },
  { image: "/banners/anime-03.webp", title: "追番日历", subtitle: "本季新番一网打尽", href: "/anime", ctaLabel: "去追番" },
  { image: "/banners/drama-04.webp", title: "热播剧场", subtitle: "口碑佳作即点即看", href: "/drama", ctaLabel: "立即观看" },
  { image: "/banners/anime-05.webp", title: "音乐", subtitle: "海量专辑随心畅听", href: "/music", ctaLabel: "去听歌" },
];
const heroSlidesJa: HeroSlide[] = [
  { image: "/banners/anime-01.webp", title: "アニメ", subtitle: "最新アニメを続々更新", href: "/anime", ctaLabel: "探索する" },
  { image: "/banners/drama-02.webp", title: "ドラマ", subtitle: "厳選ドラマと映画", href: "/drama", ctaLabel: "探索する" },
  { image: "/banners/anime-03.webp", title: "新番カレンダー", subtitle: "今期の新作をチェック", href: "/anime", ctaLabel: "見に行く" },
  { image: "/banners/drama-04.webp", title: "ヒット劇場", subtitle: "話題作をすぐ再生", href: "/drama", ctaLabel: "今すぐ見る" },
  { image: "/banners/anime-05.webp", title: "音楽", subtitle: "豊富なアルバムを楽しむ", href: "/music", ctaLabel: "聴きに行く" },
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
      <HeroShowcase slides={zh ? heroSlidesZh : heroSlidesJa} />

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
