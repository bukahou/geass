"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { Video, TrendingUp, Heart, Clock, Lock } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { MediaCard, MediaGrid, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media";
import { LoginModal } from "@/components/auth";
import { useAuthStore } from "@/store/authStore";
import { listAv, getAvById, incrementAvView, type Av } from "@/api/av";
import { avDetailToMediaItem, type MediaItemBase } from "@/utils/mediaAdapter";
import { buildCoverUrl } from "@/utils/media-url";
import { runtimeBadge } from "@/utils/mediaBadge";
import { usePlayerStore } from "@/store/playerStore";
import type { BaseMediaInfo } from "@/types/media";

type SortType = "release" | "view" | "favorite";

const sortOptions: { key: SortType; icon: typeof Clock }[] = [
  { key: "release", icon: Clock },
  { key: "view", icon: TrendingUp },
  { key: "favorite", icon: Heart },
];

// 将 Av 转换为 BaseMediaInfo 用于 MediaCard
function avToBaseMedia(av: Av): BaseMediaInfo {
  return {
    id: av.id,
    cnName: av.title || av.code,
    jpName: av.code,
    imageURL: buildCoverUrl(av.coverUrl, "av"),
    viewCount: av.viewCount ?? 0,
    favoriteCount: av.favoriteCount ?? 0,
    badge: runtimeBadge(av.duration),
  };
}

export default function VideoPage() {
  const router = useRouter();
  const locale = useLocale();
  const tVideo = useTranslations("video");
  const tFilter = useTranslations("filter");
  const tCommon = useTranslations("common");
  const tAuth = useTranslations("auth");

  const { isAuthenticated, isLoading: authLoading } = useAuthStore();

  const [sortBy, setSortBy] = useState<SortType>("release");
  const [isLoading, setIsLoading] = useState(false);
  const [avList, setAvList] = useState<Av[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);
  const [showLoginModal, setShowLoginModal] = useState(false);

  // 详情弹窗状态
  const [selectedItem, setSelectedItem] = useState<MediaItemBase | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

  // av 单视频播放 URL 表 (只第 1 集), 播放时写入 playerStore
  const episodeUrlsRef = useRef<Map<number, string>>(new Map());

  // 加载数据
  const loadData = useCallback(
    async (pageNum: number, sort: SortType, append = false) => {
      if (!isAuthenticated) return;

      setIsLoading(true);
      try {
        const pageSize = 24;
        const pageData = await listAv({ order: sort, page: pageNum, pageSize });
        const list = pageData?.list ?? [];
        if (list.length > 0) {
          if (append) {
            setAvList((prev) => [...prev, ...list]);
          } else {
            setAvList(list);
          }
          setHasMore(list.length === pageSize);
        }
      } catch (error) {
        console.error("Load AV list failed:", error);
      } finally {
        setIsLoading(false);
      }
    },
    [isAuthenticated]
  );

  // 认证检查
  useEffect(() => {
    if (!authLoading && !isAuthenticated) {
      setShowLoginModal(true);
    }
  }, [authLoading, isAuthenticated]);

  // 初始加载
  useEffect(() => {
    if (isAuthenticated) {
      loadData(1, sortBy);
    }
  }, [isAuthenticated, sortBy, loadData]);

  // 排序变化
  const handleSortChange = useCallback((sort: SortType) => {
    setSortBy(sort);
    setPage(1);
  }, []);

  // 加载更多
  const handleLoadMore = useCallback(() => {
    const nextPage = page + 1;
    setPage(nextPage);
    loadData(nextPage, sortBy, true);
  }, [page, sortBy, loadData]);

  // 打开详情弹窗
  const handleCardClick = useCallback(async (av: Av) => {
    try {
      const detail = await getAvById(av.id); // AvDetail { av, url, tagIds }
      episodeUrlsRef.current = new Map([[1, detail.url]]);
      const mediaItem = avDetailToMediaItem(detail);
      mediaItem.imageURL = buildCoverUrl(detail.av.coverUrl, "av");
      setSelectedItem(mediaItem);
      setIsDetailOpen(true);
    } catch (error) {
      console.error("Failed to fetch AV details:", error);
    }
  }, []);

  // 关闭详情弹窗
  const handleCloseDetail = useCallback(() => {
    setIsDetailOpen(false);
    setSelectedItem(null);
  }, []);

  // 处理播放
  const handlePlay = useCallback(
    (item: MediaItemBase, episode: number) => {
      const urls = episodeUrlsRef.current;
      usePlayerStore.getState().setEpisodeUrls(urls);
      incrementAvView(item.id).catch(() => {});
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

  // 登录成功后关闭弹窗
  const handleLoginClose = useCallback(() => {
    setShowLoginModal(false);
    if (!isAuthenticated) {
      router.push("/");
    }
  }, [isAuthenticated, router]);

  const sortLabels: Record<SortType, string> = {
    release: tFilter("latest"),
    view: tFilter("mostViewed"),
    favorite: tFilter("mostFavorited"),
  };

  // 加载中
  if (authLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <LoadingSpinner size="lg" />
      </div>
    );
  }

  // 未登录显示
  if (!isAuthenticated) {
    return (
      <>
        <div className="max-w-7xl mx-auto px-4 py-8">
          <div className="text-center py-16">
            <div className="w-20 h-20 mx-auto mb-6 rounded-full bg-gray-100 dark:bg-gray-800 flex items-center justify-center">
              <Lock className="w-10 h-10 text-gray-400" />
            </div>
            <h2 className="text-xl font-semibold text-gray-800 dark:text-gray-200 mb-2">
              {tAuth("loginRequired")}
            </h2>
            <p className="text-gray-500 dark:text-gray-400 mb-6">
              {tVideo("subtitle")}
            </p>
            <button
              onClick={() => setShowLoginModal(true)}
              className="px-6 py-3 rounded-lg font-medium text-white bg-gradient-to-r from-purple-500 to-red-500 hover:from-purple-600 hover:to-red-600 transition-all"
            >
              {tAuth("login")}
            </button>
          </div>
        </div>
        <LoginModal
          isOpen={showLoginModal}
          onClose={handleLoginClose}
        />
      </>
    );
  }

  return (
    <div className="max-w-7xl mx-auto px-4 py-8">
      {/* Page Header */}
      <div className="flex items-center gap-3 mb-8">
        <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-blue-500 to-cyan-500 flex items-center justify-center">
          <Video className="w-6 h-6 text-white" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">
            {tVideo("title")}
          </h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {tVideo("subtitle")}
          </p>
        </div>
      </div>

      {/* Filter Bar */}
      <div className="flex flex-wrap items-center gap-4 mb-8">
        <span className="text-sm text-gray-500 dark:text-gray-400">
          {tFilter("sortBy")}:
        </span>
        <div className="flex gap-2">
          {sortOptions.map((option) => {
            const Icon = option.icon;
            const isActive = sortBy === option.key;
            return (
              <button
                key={option.key}
                onClick={() => handleSortChange(option.key)}
                className={`flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-medium
                           transition-all duration-200
                           ${
                             isActive
                               ? "bg-blue-100 dark:bg-blue-900/30 text-blue-700 dark:text-blue-300"
                               : "bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-700"
                           }`}
              >
                <Icon className="w-4 h-4" />
                {sortLabels[option.key]}
              </button>
            );
          })}
        </div>
      </div>

      {/* Content */}
      {isLoading && avList.length === 0 ? (
        <div className="flex justify-center py-16">
          <LoadingSpinner size="lg" />
        </div>
      ) : avList.length === 0 ? (
        <div className="text-center py-16">
          <Video className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
          <p className="text-gray-500 dark:text-gray-400">{tCommon("noData")}</p>
        </div>
      ) : (
        <>
          <MediaGrid>
            {avList.map((av) => (
              <MediaCard
                key={av.id}
                item={avToBaseMedia(av)}
                onClick={() => handleCardClick(av)}
              />
            ))}
          </MediaGrid>

          {/* Load More */}
          {hasMore && (
            <div className="flex justify-center mt-8">
              <button
                onClick={handleLoadMore}
                disabled={isLoading}
                className="px-6 py-3 rounded-lg font-medium text-white bg-gradient-to-r from-blue-500 to-cyan-500 hover:from-blue-600 hover:to-cyan-600 disabled:opacity-50 transition-all"
              >
                {isLoading ? tCommon("loading") : tCommon("viewMore")}
              </button>
            </div>
          )}
        </>
      )}

      {/* 详情弹窗 */}
      <MediaDetailModal
        item={selectedItem}
        isOpen={isDetailOpen}
        onClose={handleCloseDetail}
        onPlay={handlePlay}
      />
    </div>
  );
}
