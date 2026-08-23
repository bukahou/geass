"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { Heart, Film, Video, Music, PlayCircle, Tv, Box, Clapperboard } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { useAuthStore } from "@/store/authStore";
import { useFavoriteStore } from "@/store/favoriteStore";
import { MediaCard, MediaGrid, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media";
import { listFavorites, type MediaType, type FavoriteItem } from "@/api/favorites";
import { buildCoverUrl } from "@/utils/media-url";
import { cardLayoutForMediaType } from "@/config/mediaResources";
import type { MediaItemBase } from "@/utils/mediaAdapter";
import { loadPlayableMedia } from "@/utils/playableMedia";
import { usePlayerStore } from "@/store/playerStore";
import type { BaseMediaInfo } from "@/types/media";
import { HeroBanner } from "@/components/media/HeroBanner";

// 媒体类型选项
const mediaTypeOptions: { key: MediaType; icon: typeof Film }[] = [
  { key: "anime", icon: Film },
  { key: "drama", icon: Tv },
  { key: "movie", icon: Clapperboard },
  { key: "av", icon: Video },
  { key: "ura_anime", icon: PlayCircle },
  { key: "threed", icon: Box },
  { key: "clip", icon: Clapperboard },
  { key: "album", icon: Music },
];

// 收藏列表只有轻量 mediaInfo (id/title/coverUrl); 卡片够用, 详情/播放点进资源页再取全量。
function favItemToBaseMedia(fav: FavoriteItem): BaseMediaInfo {
  const mi = fav.mediaInfo;
  return {
    id: fav.mediaId,
    cnName: mi?.title || "",
    jpName: mi?.title || "",
    imageURL: buildCoverUrl(mi?.coverUrl, fav.mediaType as MediaType),
    viewCount: 0,
    favoriteCount: 0,
  };
}

export default function FavoritesPage() {
  const router = useRouter();
  const locale = useLocale();
  const t = useTranslations("favorites");
  const tNav = useTranslations("nav");
  const tCommon = useTranslations("common");

  const { isAuthenticated, isLoading: authLoading } = useAuthStore();
  const { setFavorited } = useFavoriteStore();

  const [activeType, setActiveType] = useState<MediaType | "all">("all");
  const [favorites, setFavorites] = useState<FavoriteItem[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);

  // 详情弹窗状态
  const [selectedItem, setSelectedItem] = useState<MediaItemBase | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

  // 懒加载 ref
  const loadMoreRef = useRef<HTMLDivElement>(null);
  const isLoadingRef = useRef(false);
  // 点击项的每集 URL 表 (播放时写入 playerStore)
  const episodeUrlsRef = useRef<Map<number, string>>(new Map());

  // 未登录重定向
  useEffect(() => {
    if (!authLoading && !isAuthenticated) {
      router.push("/");
    }
  }, [authLoading, isAuthenticated, router]);

  // 加载收藏列表
  const loadFavorites = useCallback(async (pageNum: number, type: MediaType | "all", append = false) => {
    if (isLoadingRef.current) return;
    isLoadingRef.current = true;
    setIsLoading(true);

    try {
      const pageSize = 24;
      // 新 BFF 返回裸 FavoritePage {list, total, pageSize}
      const pageData = await listFavorites({
        ...(type !== "all" && { mediaType: type }),
        page: pageNum,
        pageSize,
      });
      const items = pageData?.list ?? [];
      const total = pageData?.total ?? 0;

      if (append) {
        setFavorites((prev) => [...prev, ...items]);
      } else {
        setFavorites(items);
      }

      setHasMore(items.length === pageSize && (append ? favorites.length + items.length : items.length) < total);

      // 更新本地收藏状态
      items.forEach((fav) => {
        setFavorited(fav.mediaType as MediaType, fav.mediaId, true);
      });
    } catch (error) {
      console.error("Load favorites failed:", error);
    } finally {
      setIsLoading(false);
      isLoadingRef.current = false;
    }
  }, [setFavorited, favorites.length]);

  // 初始加载
  useEffect(() => {
    if (isAuthenticated) {
      setPage(1);
      setFavorites([]);
      loadFavorites(1, activeType, false);
    }
  }, [isAuthenticated, activeType]);

  // 懒加载 IntersectionObserver
  useEffect(() => {
    if (favorites.length === 0 || !hasMore) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoadingRef.current) {
          const nextPage = page + 1;
          setPage(nextPage);
          loadFavorites(nextPage, activeType, true);
        }
      },
      { threshold: 0.1, rootMargin: "100px" }
    );

    const currentRef = loadMoreRef.current;
    if (currentRef) {
      observer.observe(currentRef);
    }

    return () => {
      if (currentRef) {
        observer.unobserve(currentRef);
      }
    };
  }, [hasMore, page, activeType, favorites.length, loadFavorites]);

  // 切换类型
  const handleTypeChange = useCallback((type: MediaType | "all") => {
    setActiveType(type);
    setPage(1);
    setHasMore(true);
  }, []);

  // 打开详情 - 按 mediaType 取对应资源完整详情 (含 episodes + 播放 URL)
  const handleCardClick = useCallback(async (favorite: FavoriteItem) => {
    try {
      const playable = await loadPlayableMedia(favorite.mediaType, favorite.mediaId);
      if (!playable) return;
      episodeUrlsRef.current = playable.episodeUrls;
      setSelectedItem(playable.item);
      setIsDetailOpen(true);
    } catch (error) {
      console.error("Failed to load media detail:", error);
    }
  }, []);

  // 播放 - 每集完整 URL 走 playerStore
  const handlePlay = useCallback(
    (item: MediaItemBase, episode: number) => {
      const urls = episodeUrlsRef.current;
      usePlayerStore.getState().setEpisodeUrls(urls);
      const params = new URLSearchParams({
        title: item.title,
        subtitle: item.subtitle || "",
        url: urls.get(episode) || "",
        episodes: item.totalEpisodes.toString(),
        ep: episode.toString(),
        type: item.itemType,
        id: item.id.toString(),
      });
      router.push(`/player?${params.toString()}`);
    },
    [router]
  );

  // 获取类型标签
  const getTypeLabel = (type: MediaType | "all"): string => {
    if (type === "all") return t("all");
    const labels: Record<MediaType, string> = {
      anime: tNav("anime"),
      drama: tNav("drama"),
      movie: tNav("movie"),
      av: tNav("video"),
      ura_anime: tNav("uraAnime"),
      threed: tNav("threed"),
      clip: tNav("clip"),
      album: tNav("music"),
    };
    return labels[type];
  };

  if (authLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <LoadingSpinner size="lg" />
      </div>
    );
  }

  if (!isAuthenticated) {
    return null;
  }

  return (
    <>
      <HeroBanner images={["/banners/search-background.webp"]} title={locale === "zh" ? "我的收藏" : "お気に入り"} height="compact" />
    <div className="max-w-7xl mx-auto px-4 py-8">
      {/* 页面标题 */}
      <div className="flex items-center gap-3 mb-6">
        <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-red-500 to-pink-500 flex items-center justify-center">
          <Heart className="w-5 h-5 text-white" />
        </div>
        <div>
          <h1 className="text-xl font-bold text-gray-800 dark:text-gray-200">
            {t("title")}
          </h1>
        </div>
      </div>

      {/* 类型筛选 */}
      <div className="flex flex-wrap items-center gap-2 mb-6">
        <button
          onClick={() => handleTypeChange("all")}
          className={`px-3 py-1.5 rounded-lg text-sm font-medium transition-colors ${
            activeType === "all"
              ? "bg-gradient-to-r from-purple-500 to-red-500 text-white"
              : "bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-700"
          }`}
        >
          {t("all")}
        </button>
        {mediaTypeOptions.map((option) => {
          const Icon = option.icon;
          return (
            <button
              key={option.key}
              onClick={() => handleTypeChange(option.key)}
              className={`flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm font-medium transition-colors ${
                activeType === option.key
                  ? "bg-gradient-to-r from-purple-500 to-red-500 text-white"
                  : "bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-700"
              }`}
            >
              <Icon className="w-4 h-4" />
              {getTypeLabel(option.key)}
            </button>
          );
        })}
      </div>

      {/* 收藏列表 */}
      {isLoading && favorites.length === 0 ? (
        <div className="flex justify-center py-16">
          <LoadingSpinner size="lg" />
        </div>
      ) : favorites.length === 0 ? (
        <div className="text-center py-16">
          <Heart className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
          <p className="text-gray-500 dark:text-gray-400">{t("empty")}</p>
        </div>
      ) : (
        <>
          <MediaGrid>
            {favorites.map((favorite) => {
              if (!favorite.mediaInfo) {
                // 没有 media 详情 (下游 enrich 失败), 显示占位
                return (
                  <div
                    key={favorite.id}
                    className="media-card bg-gray-100 dark:bg-gray-800 flex items-center justify-center aspect-[3/4]"
                  >
                    <span className="text-gray-400">{favorite.mediaId}</span>
                  </div>
                );
              }
              return (
                <MediaCard
                  key={favorite.id}
                  item={favItemToBaseMedia(favorite)}
                  layout={cardLayoutForMediaType(favorite.mediaType)}
                  onClick={() => handleCardClick(favorite)}
                />
              );
            })}
          </MediaGrid>

          {/* 懒加载触发器 */}
          <div ref={loadMoreRef} className="flex justify-center py-8">
            {isLoading && <LoadingSpinner size="md" />}
            {!hasMore && favorites.length > 0 && (
              <p className="text-gray-400 dark:text-gray-500 text-sm">
                {tCommon("noMoreData")}
              </p>
            )}
          </div>
        </>
      )}

      {/* 详情弹窗 */}
      <MediaDetailModal
        item={selectedItem}
        isOpen={isDetailOpen}
        onClose={() => {
          setIsDetailOpen(false);
          setSelectedItem(null);
        }}
        onPlay={handlePlay}
      />
    </div>
    </>
  );
}
