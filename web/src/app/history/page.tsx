"use client";

import { useState, useEffect, useCallback, useRef, useMemo } from "react";
import { useRouter } from "next/navigation";
import Image from "next/image";
import {
  Clock,
  Film,
  Video,
  Music,
  PlayCircle,
  Trash2,
  Play,
  AlertCircle,
  Tv,
  Box,
  Clapperboard,
} from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { useAuthStore } from "@/store/authStore";
import { useHistoryStore } from "@/store/historyStore";
import { LoadingSpinner } from "@/components/ui";
import { getHistoryList, type History } from "@/api/history";
import type { MediaType } from "@/api/favorites";
import { buildCoverUrl } from "@/utils/media-url";
import { cardLayoutForMediaType } from "@/config/mediaResources";
import { cardAspectClass } from "@/components/ui";
import { loadPlayableMedia } from "@/utils/playableMedia";
import { usePlayerStore } from "@/store/playerStore";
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

// 扩展历史项包含媒体详情
interface HistoryWithMedia extends History {
  media?: {
    title: string;
    subtitle?: string;
    coverUrl: string;
    folderUrl?: string;
    totalEpisodes?: number;
  };
  mediaInfo?: any;
}

// 按日期分组的历史
interface GroupedHistory {
  dateKey: string;
  dateLabel: string;
  items: HistoryWithMedia[];
}

// 从 mediaInfo 提取媒体信息
function extractMediaInfo(mediaType: string, mediaInfo: any): HistoryWithMedia["media"] | undefined {
  if (!mediaInfo) return undefined;

  switch (mediaType) {
    case "anime":
      return {
        title: mediaInfo.title || mediaInfo.titleCn || mediaInfo.titleJp || mediaInfo.cnName || mediaInfo.jpName || "",
        subtitle: mediaInfo.titleJp || mediaInfo.jpName || "",
        coverUrl: mediaInfo.coverUrl || mediaInfo.imageURL || "",
        folderUrl: mediaInfo.mediaFolder || mediaInfo.videoURL || "",
        totalEpisodes: mediaInfo.totalEpisodes || mediaInfo.episodes || 1,
      };
    case "drama":
      return {
        title: mediaInfo.titleCn || mediaInfo.titleOriginal || "",
        subtitle: mediaInfo.titleOriginal || mediaInfo.actors || "",
        coverUrl: mediaInfo.coverUrl || "",
        folderUrl: mediaInfo.mediaFolder || "",
        totalEpisodes: mediaInfo.totalEpisodes || 1,
      };
    case "av":
      return {
        title: mediaInfo.title || "",
        subtitle: mediaInfo.code || "",
        coverUrl: mediaInfo.coverUrl || "",
        folderUrl: mediaInfo.mediaFolder || "",
        totalEpisodes: 1,
      };
    case "ura_anime":
      return {
        title: mediaInfo.titleJp || mediaInfo.title || "",
        coverUrl: mediaInfo.coverUrl || mediaInfo.imageURL || "",
        folderUrl: mediaInfo.mediaFolder || mediaInfo.videoURL || "",
        totalEpisodes: mediaInfo.episodes || 1,
      };
    case "threed":
      return {
        title: mediaInfo.title || "",
        subtitle: mediaInfo.studio || "",
        coverUrl: mediaInfo.coverUrl || mediaInfo.imageURL || "",
        folderUrl: mediaInfo.mediaFolder || "",
        totalEpisodes: mediaInfo.totalEpisodes || 1,
      };
    case "clip":
      return {
        title: mediaInfo.title || "",
        subtitle: mediaInfo.actors || mediaInfo.maker || "",
        coverUrl: mediaInfo.coverUrl || mediaInfo.imageURL || "",
        folderUrl: mediaInfo.mediaFolder || "",
        totalEpisodes: mediaInfo.totalEpisodes || 1,
      };
    case "movie":
      // 电影恒单集; 后端 mediaInfo 主标题即 title_cn
      return {
        title: mediaInfo.title || "",
        subtitle: mediaInfo.titleOriginal || "",
        coverUrl: mediaInfo.coverUrl || "",
        folderUrl: mediaInfo.mediaFolder || "",
        totalEpisodes: 1,
      };
    default:
      // 兜底: 历史接口的 mediaInfo 本就是类型无关的 {title, coverUrl},
      // 新媒体类型上线时即使这里没来得及加 case, 也别降级成 "ID: xxx" + 空封面
      // (movie 曾在此栽过 —— 后端/移动端都正常, 仅 web 因漏 case 显示绿块)
      return {
        title: mediaInfo.title || "",
        coverUrl: mediaInfo.coverUrl || "",
        folderUrl: "",
        totalEpisodes: 1,
      };
  }
}

// 获取日期key (YYYY-MM-DD)
function getDateKey(dateStr: string): string {
  const date = new Date(dateStr);
  return date.toISOString().split("T")[0];
}

export default function HistoryPage() {
  const router = useRouter();
  const locale = useLocale();
  const t = useTranslations("history");
  const tNav = useTranslations("nav");
  const tCommon = useTranslations("common");

  const { isAuthenticated, isLoading: authLoading } = useAuthStore();
  const { removeHistory, clearAllHistory } = useHistoryStore();

  const [activeType, setActiveType] = useState<MediaType | "all">("all");
  const [historyList, setHistoryList] = useState<HistoryWithMedia[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);
  const [showClearConfirm, setShowClearConfirm] = useState(false);

  // 懒加载 ref
  const loadMoreRef = useRef<HTMLDivElement>(null);
  const isLoadingRef = useRef(false);

  // 未登录重定向
  useEffect(() => {
    if (!authLoading && !isAuthenticated) {
      router.push("/");
    }
  }, [authLoading, isAuthenticated, router]);

  // 加载历史列表
  const loadHistory = useCallback(
    async (pageNum: number, type: MediaType | "all", append = false) => {
      if (isLoadingRef.current) return;
      isLoadingRef.current = true;
      setIsLoading(true);

      try {
        const pageSize = 30;
        // 新 BFF 返回裸 HistoryPage {list, total, pageSize}
        const pageData = await getHistoryList({
          ...(type !== "all" && { mediaType: type }),
          page: pageNum,
          pageSize,
        });
        const items = (pageData?.list ?? []) as typeof historyList;
        const total = pageData?.total ?? 0;

        if (append) {
          setHistoryList((prev) => [...prev, ...items]);
        } else {
          setHistoryList(items);
        }

        setHasMore(items.length === pageSize && (append ? historyList.length + items.length : items.length) < total);
      } catch (error) {
        console.error("Load history failed:", error);
      } finally {
        setIsLoading(false);
        isLoadingRef.current = false;
      }
    },
    [historyList.length]
  );

  // 初始加载
  useEffect(() => {
    if (isAuthenticated) {
      setPage(1);
      setHistoryList([]);
      loadHistory(1, activeType, false);
    }
  }, [isAuthenticated, activeType]);

  // 懒加载 IntersectionObserver
  useEffect(() => {
    if (historyList.length === 0 || !hasMore) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoadingRef.current) {
          const nextPage = page + 1;
          setPage(nextPage);
          loadHistory(nextPage, activeType, true);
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
  }, [hasMore, page, activeType, historyList.length, loadHistory]);

  // 按日期分组历史记录
  const groupedHistory = useMemo((): GroupedHistory[] => {
    const groups = new Map<string, HistoryWithMedia[]>();

    historyList.forEach((history) => {
      const dateKey = getDateKey(history.playedAt ?? "");
      if (!groups.has(dateKey)) {
        groups.set(dateKey, []);
      }
      groups.get(dateKey)!.push(history);
    });

    const now = new Date();
    const today = getDateKey(now.toISOString());
    const yesterday = getDateKey(new Date(now.getTime() - 86400000).toISOString());

    return Array.from(groups.entries())
      .sort((a, b) => b[0].localeCompare(a[0]))
      .map(([dateKey, items]) => {
        let dateLabel: string;
        if (dateKey === today) {
          dateLabel = t("today");
        } else if (dateKey === yesterday) {
          dateLabel = t("yesterday");
        } else {
          const date = new Date(dateKey);
          const diffDays = Math.floor((now.getTime() - date.getTime()) / 86400000);
          if (diffDays < 7) {
            dateLabel = t("daysAgo", { count: diffDays });
          } else {
            dateLabel = date.toLocaleDateString(locale === "zh" ? "zh-CN" : "ja-JP", {
              month: "long",
              day: "numeric",
            });
          }
        }
        return { dateKey, dateLabel, items };
      });
  }, [historyList, locale, t]);

  // 切换类型
  const handleTypeChange = useCallback((type: MediaType | "all") => {
    setActiveType(type);
    setPage(1);
    setHasMore(true);
  }, []);

  // 继续播放 - 取完整详情拿到该集 URL, 从上次进度续播
  const handleContinuePlay = useCallback(
    async (history: HistoryWithMedia) => {
      try {
        const playable = await loadPlayableMedia(history.mediaType, history.mediaId);
        if (!playable) return;
        usePlayerStore.getState().setEpisodeUrls(playable.episodeUrls);
        const ep = history.episode || 1;
        const params = new URLSearchParams({
          title: playable.item.title,
          subtitle: playable.item.subtitle || "",
          url: playable.episodeUrls.get(ep) || "",
          episodes: playable.item.totalEpisodes.toString(),
          ep: ep.toString(),
          type: history.mediaType,
          id: history.mediaId.toString(),
          startTime: (history.watchDuration ?? 0).toString(),
        });
        router.push(`/player?${params.toString()}`);
      } catch (error) {
        console.error("Failed to load media for play:", error);
      }
    },
    [router]
  );

  // 删除单条历史
  const handleDelete = useCallback(
    async (history: HistoryWithMedia) => {
      try {
        await removeHistory(history.mediaType as MediaType, history.mediaId);
        setHistoryList((prev) => prev.filter((h) => h.id !== history.id));
      } catch (error) {
        console.error("Delete history failed:", error);
      }
    },
    [removeHistory]
  );

  // 清空所有历史
  const handleClearAll = useCallback(async () => {
    try {
      await clearAllHistory();
      setHistoryList([]);
      setShowClearConfirm(false);
    } catch (error) {
      console.error("Clear history failed:", error);
    }
  }, [clearAllHistory]);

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
      <HeroBanner images={["/banners/search-background.webp"]} title={locale === "zh" ? "观看历史" : "視聴履歴"} height="compact" />
    <div className="max-w-7xl mx-auto px-4 py-8">
      {/* 页面标题 */}
      <div className="flex items-center justify-between mb-6">
        <div className="flex items-center gap-3">
          <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-blue-500 to-purple-500 flex items-center justify-center">
            <Clock className="w-5 h-5 text-white" />
          </div>
          <div>
            <h1 className="text-xl font-bold text-gray-800 dark:text-gray-200">
              {t("title")}
            </h1>
          </div>
        </div>

        {/* 清空按钮 */}
        {historyList.length > 0 && (
          <button
            onClick={() => setShowClearConfirm(true)}
            className="flex items-center gap-2 px-3 py-1.5 rounded-lg text-sm font-medium text-red-600 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-900/20 transition-colors"
          >
            <Trash2 className="w-4 h-4" />
            {t("clearAll")}
          </button>
        )}
      </div>

      {/* 类型筛选 */}
      <div className="flex flex-wrap items-center gap-2 mb-6">
        <button
          onClick={() => handleTypeChange("all")}
          className={`px-3 py-1.5 rounded-lg text-sm font-medium transition-colors ${
            activeType === "all"
              ? "bg-gradient-to-r from-purple-500 to-blue-500 text-white"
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
                  ? "bg-gradient-to-r from-purple-500 to-blue-500 text-white"
                  : "bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-700"
              }`}
            >
              <Icon className="w-4 h-4" />
              {getTypeLabel(option.key)}
            </button>
          );
        })}
      </div>

      {/* 历史列表 - 按日期分组 */}
      {isLoading && historyList.length === 0 ? (
        <div className="flex justify-center py-16">
          <LoadingSpinner size="lg" />
        </div>
      ) : historyList.length === 0 ? (
        <div className="text-center py-16">
          <Clock className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
          <p className="text-gray-500 dark:text-gray-400">{t("empty")}</p>
        </div>
      ) : (
        <div className="space-y-8">
          {groupedHistory.map((group) => (
            <div key={group.dateKey}>
              {/* 日期标题 */}
              <h2 className="text-sm font-medium text-gray-500 dark:text-gray-400 mb-3 flex items-center gap-2">
                <Clock className="w-4 h-4" />
                {group.dateLabel}
                <span className="text-gray-400 dark:text-gray-500">({group.items.length})</span>
              </h2>

              {/* 横向卡片列表 - 最多6个一行 */}
              <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 gap-4">
                {group.items.map((history) => {
                  const media = history.media || extractMediaInfo(history.mediaType, history.mediaInfo);
                  return (
                    <div
                      key={history.id}
                      className="group relative bg-white dark:bg-gray-800 rounded-lg overflow-hidden shadow-sm hover:shadow-md transition-all"
                    >
                      {/* 封面 */}
                      <div
                        className={`relative ${cardAspectClass(cardLayoutForMediaType(history.mediaType))} cursor-pointer`}
                        onClick={() => handleContinuePlay(history)}
                      >
                        <Image
                          src={media ? buildCoverUrl(media.coverUrl) : "/placeholder.png"}
                          alt={media?.title || ""}
                          fill
                          className="object-cover"
                          sizes="(max-width: 640px) 50vw, (max-width: 768px) 33vw, (max-width: 1024px) 25vw, 16vw"
                        />

                        {/* 进度条 */}
                        <div className="absolute bottom-0 left-0 right-0 h-1 bg-black/50">
                          <div
                            className="h-full bg-gradient-to-r from-purple-500 to-red-500"
                            style={{ width: `${history.progressPercent}%` }}
                          />
                        </div>

                        {/* 播放按钮 hover */}
                        <div className="absolute inset-0 bg-black/40 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center">
                          <div className="w-12 h-12 rounded-full bg-white/90 flex items-center justify-center">
                            <Play className="w-6 h-6 text-purple-600 fill-current ml-1" />
                          </div>
                        </div>

                        {/* 集数标签 */}
                        {history.episode && (
                          <div className="absolute top-2 left-2 px-2 py-0.5 rounded bg-black/60 text-white text-xs">
                            EP{history.episode}
                          </div>
                        )}

                        {/* 删除按钮 */}
                        <button
                          onClick={(e) => {
                            e.stopPropagation();
                            handleDelete(history);
                          }}
                          className="absolute top-2 right-2 p-1.5 rounded-full bg-black/60 text-white opacity-0 group-hover:opacity-100 transition-opacity hover:bg-red-500"
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>

                      {/* 标题 */}
                      <div className="p-2">
                        <p className="text-sm font-medium text-gray-800 dark:text-gray-200 line-clamp-2 leading-tight">
                          {media?.title || `ID: ${history.mediaId}`}
                        </p>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          ))}

          {/* 懒加载触发器 */}
          <div ref={loadMoreRef} className="flex justify-center py-4">
            {isLoading && <LoadingSpinner size="md" />}
            {!hasMore && historyList.length > 0 && (
              <p className="text-gray-400 dark:text-gray-500 text-sm">
                {tCommon("noMoreData")}
              </p>
            )}
          </div>
        </div>
      )}

      {/* 清空确认弹窗 */}
      {showClearConfirm && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50">
          <div className="bg-white dark:bg-gray-800 rounded-2xl p-6 max-w-sm mx-4 shadow-xl">
            <div className="flex items-center gap-3 mb-4">
              <AlertCircle className="w-6 h-6 text-red-500" />
              <h3 className="text-lg font-medium text-gray-800 dark:text-gray-200">
                {t("confirmClearTitle")}
              </h3>
            </div>
            <p className="text-gray-600 dark:text-gray-400 mb-6">
              {t("confirmClearMessage")}
            </p>
            <div className="flex gap-3">
              <button
                onClick={() => setShowClearConfirm(false)}
                className="flex-1 px-4 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-700 transition-colors"
              >
                {tCommon("cancel")}
              </button>
              <button
                onClick={handleClearAll}
                className="flex-1 px-4 py-2 rounded-lg bg-red-500 text-white hover:bg-red-600 transition-colors"
              >
                {t("clearAll")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
    </>
  );
}
