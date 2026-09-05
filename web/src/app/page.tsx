"use client";

/**
 * 首页 — 内容聚合页 (对齐 iOS 内容型首页, 替代旧"静态分类链接卡")。
 * Hero 轮播 + 继续观看 + 高分电影 + 各分类"最新"横滑架 (成人架仅 role>=2 可见)。
 *
 * 横滑架的资源集合不在这里手写, 而是从 config/siteNav.ts 派生 —— 与左侧导航
 * 同一份清单、同一顺序、同一门禁。新资源只需在那边加一行, 首页自动出架。
 */
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useLocale } from "next-intl";
import { HeroShowcase, type HeroSlide } from "@/components/home/HeroShowcase";
import { HomeShelf } from "@/components/home/HomeShelf";
import { ContinueWatchingShelf } from "@/components/home/ContinueWatchingShelf";
import { MediaDetailModal } from "@/components/media";
import { mediaResources } from "@/config/mediaResources";
import { visibleNavEntries, type NavEntry } from "@/config/siteNav";
import { queryAlbums, type Album } from "@/api/album";
import { buildCoverUrl } from "@/utils/media-url";
import { useMediaDetailPlayback } from "@/hooks/useMediaDetailPlayback";
import { useHasPermission } from "@/store/authStore";
import type { MediaListQuery } from "@/config/mediaResourceTypes";
import type { BaseMediaInfo } from "@/types/media";

const SHELF_SIZE = 12;
const MUSIC_HREF = "/music";

const latestQuery: MediaListQuery = { sort: "release", keyword: "", tagId: null, extra: {} };
/** 高分电影架: 电影是唯一全量有评分且 API 支持 rating 排序的公开资源 */
const topRatedQuery: MediaListQuery = { sort: "rating", keyword: "", tagId: null, extra: {} };

/** 首页 Hero slides: 每公开分类一张 (去重; 音乐用 iOS 检索页 search-music 素材) */
const heroSlidesZh: HeroSlide[] = [
  { image: "/banners/anime-01.webp", title: "动漫", subtitle: "最新番剧, 持续更新", href: "/anime", ctaLabel: "开始探索" },
  { image: "/banners/drama-02.webp", title: "影视剧", subtitle: "精选电视剧", href: "/drama", ctaLabel: "开始探索" },
  { image: "/banners/movie-01.webp", title: "电影", subtitle: "高分佳作, 完整元数据", href: "/movie", ctaLabel: "开始探索" },
  { image: "/banners/search-music.webp", title: "音乐", subtitle: "海量专辑随心畅听", href: MUSIC_HREF, ctaLabel: "去听歌" },
];
const heroSlidesJa: HeroSlide[] = [
  { image: "/banners/anime-01.webp", title: "アニメ", subtitle: "最新アニメを続々更新", href: "/anime", ctaLabel: "探索する" },
  { image: "/banners/drama-02.webp", title: "ドラマ", subtitle: "厳選ドラマ", href: "/drama", ctaLabel: "探索する" },
  { image: "/banners/movie-01.webp", title: "映画", subtitle: "高評価の名作を揃えて", href: "/movie", ctaLabel: "探索する" },
  { image: "/banners/search-music.webp", title: "音楽", subtitle: "豊富なアルバムを楽しむ", href: MUSIC_HREF, ctaLabel: "聴きに行く" },
];

function albumToBaseMedia(a: Album): BaseMediaInfo {
  return {
    id: a.id,
    cnName: a.title,
    jpName: a.artist ?? a.title,
    imageURL: buildCoverUrl(a.coverUrl, "album"),
    viewCount: a.playCount ?? 0,
    favoriteCount: a.favoriteCount ?? 0,
  };
}

export default function HomePage() {
  const router = useRouter();
  const locale = useLocale();
  const zh = locale === "zh";
  const hasAdultAccess = useHasPermission("content:adult");

  // 横滑架按导航顺序排列; 带 resource 的条目出"最新"架, 音乐条目出专辑架
  const shelfEntries = visibleNavEntries(hasAdultAccess).filter(
    (e): e is NavEntry & { resource: NonNullable<NavEntry["resource"]> } => e.resource != null
  );

  const [shelfItems, setShelfItems] = useState<Record<string, BaseMediaInfo[]>>({});
  const [topRatedMovies, setTopRatedMovies] = useState<BaseMediaInfo[]>([]);
  const [albums, setAlbums] = useState<BaseMediaInfo[]>([]);
  const detail = useMediaDetailPlayback();

  // 各架并发取一页; 门禁变化 (登录/登出) 时重取, 成人架在无权限时根本不发请求
  useEffect(() => {
    let cancelled = false;
    for (const entry of shelfEntries) {
      mediaResources[entry.resource]
        .fetchPage(latestQuery, 1, SHELF_SIZE)
        .then((items) => {
          if (!cancelled) setShelfItems((prev) => ({ ...prev, [entry.resource]: items }));
        })
        .catch(console.error);
    }
    mediaResources.movie
      .fetchPage(topRatedQuery, 1, SHELF_SIZE)
      .then((items) => {
        if (!cancelled) setTopRatedMovies(items);
      })
      .catch(console.error);
    queryAlbums({ order: "release", page: 1, pageSize: SHELF_SIZE })
      .then((p) => {
        if (!cancelled) setAlbums((p.list ?? []).map(albumToBaseMedia));
      })
      .catch(console.error);
    return () => {
      cancelled = true;
    };
    // shelfEntries 由 hasAdultAccess 唯一决定, 以后者为依赖避免每次渲染重取
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hasAdultAccess]);

  const moreLabel = zh ? "更多" : "もっと見る";

  return (
    <div className="min-h-screen bg-neutral-950 text-white">
      <HeroShowcase slides={zh ? heroSlidesZh : heroSlidesJa} />

      <div className="max-w-7xl mx-auto px-4 pb-16 pt-6 space-y-10">
        <ContinueWatchingShelf />

        <HomeShelf
          title={zh ? "高分 · 电影" : "高評価 · 映画"}
          moreHref="/movie"
          moreLabel={moreLabel}
          layout={mediaResources.movie.cardLayout}
          items={topRatedMovies}
          onItemClick={(item) => detail.openDetail(mediaResources.movie, item.id)}
        />

        {visibleNavEntries(hasAdultAccess).map((entry) => {
          if (entry.href === MUSIC_HREF) {
            return (
              <HomeShelf
                key={entry.href}
                title={zh ? "最新 · 音乐" : "最新 · 音楽"}
                moreHref={MUSIC_HREF}
                moreLabel={moreLabel}
                layout="square"
                items={albums}
                onItemClick={() => router.push(MUSIC_HREF)}
              />
            );
          }
          if (!entry.resource) return null;
          const config = mediaResources[entry.resource];
          return (
            <HomeShelf
              key={entry.href}
              title={`最新 · ${zh ? config.titleZh : config.titleJa}`}
              moreHref={entry.href}
              moreLabel={moreLabel}
              layout={config.cardLayout}
              items={shelfItems[entry.resource] ?? []}
              onItemClick={(item) => detail.openDetail(config, item.id)}
            />
          );
        })}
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
