"use client";

/**
 * 首页 — 内容聚合页 (对齐 iOS 内容型首页, 替代旧"静态分类链接卡")。
 * Hero 轮播 + 继续观看 + 各分类"最新"横滑架 (成人架仅 role>=2 可见)。
 */
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useLocale } from "next-intl";
import { HeroShowcase, type HeroSlide } from "@/components/home/HeroShowcase";
import { HomeShelf } from "@/components/home/HomeShelf";
import { ContinueWatchingShelf } from "@/components/home/ContinueWatchingShelf";
import { MediaDetailModal } from "@/components/media";
import { mediaResources } from "@/config/mediaResources";
import { listAlbums, type Album } from "@/api/album";
import { buildCoverUrl } from "@/utils/media-url";
import { useMediaDetailPlayback } from "@/hooks/useMediaDetailPlayback";
import { useHasRole } from "@/store/authStore";
import type { MediaResourceConfig, MediaListQuery } from "@/config/mediaResourceTypes";
import type { BaseMediaInfo } from "@/types/media";

const SHELF_SIZE = 12;
const latestQuery: MediaListQuery = { sort: "release", keyword: "", tagId: null, extra: {} };

/** 首页 Hero slides: 每分类一张 (去重; 音乐用 iOS 检索页 search-music 素材) */
const heroSlidesZh: HeroSlide[] = [
  { image: "/banners/anime-01.webp", title: "动漫", subtitle: "最新番剧, 持续更新", href: "/anime", ctaLabel: "开始探索" },
  { image: "/banners/drama-02.webp", title: "影视剧", subtitle: "精选电视剧与电影", href: "/drama", ctaLabel: "开始探索" },
  { image: "/banners/search-music.webp", title: "音乐", subtitle: "海量专辑随心畅听", href: "/music", ctaLabel: "去听歌" },
];
const heroSlidesJa: HeroSlide[] = [
  { image: "/banners/anime-01.webp", title: "アニメ", subtitle: "最新アニメを続々更新", href: "/anime", ctaLabel: "探索する" },
  { image: "/banners/drama-02.webp", title: "ドラマ", subtitle: "厳選ドラマと映画", href: "/drama", ctaLabel: "探索する" },
  { image: "/banners/search-music.webp", title: "音楽", subtitle: "豊富なアルバムを楽しむ", href: "/music", ctaLabel: "聴きに行く" },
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
  const router = useRouter();
  const locale = useLocale();
  const zh = locale === "zh";
  const hasAdultAccess = useHasRole(2);

  const [shelfItems, setShelfItems] = useState<Record<string, BaseMediaInfo[]>>({});
  const [albums, setAlbums] = useState<BaseMediaInfo[]>([]);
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
    // 音乐架: 最新专辑 (album 不在 mediaResources, 单独取)
    listAlbums({ order: "release" as never, page: 1, pageSize: SHELF_SIZE })
      .then((p) => {
        if (cancelled) return;
        setAlbums(
          (p.list ?? []).map((a: Album) => ({
            id: a.id,
            cnName: a.title,
            jpName: a.artist ?? a.title,
            imageURL: buildCoverUrl(a.coverUrl, "album"),
            viewCount: a.playCount ?? 0,
            favoriteCount: a.favoriteCount ?? 0,
          }))
        );
      })
      .catch(console.error);
    return () => {
      cancelled = true;
    };
  }, [hasAdultAccess]);

  return (
    <div className="min-h-screen bg-neutral-950 text-white">
      <HeroShowcase slides={zh ? heroSlidesZh : heroSlidesJa} />

      <div className="max-w-7xl mx-auto px-4 pb-16 pt-6 space-y-10">
        <ContinueWatchingShelf />

        {/* 音乐架 (点击进音乐页) */}
        <HomeShelf
          title={zh ? "最新 · 音乐" : "最新 · 音楽"}
          moreHref="/music"
          moreLabel={zh ? "更多" : "もっと見る"}
          layout="square"
          items={albums}
          onItemClick={() => router.push("/music")}
        />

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
