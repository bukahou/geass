"use client";

import { useState, useMemo, useRef, useCallback } from "react";
import Image from "next/image";
import { useTranslations } from "next-intl";
import { Play, Clock, Eye, Film, Loader2 } from "lucide-react";
import type { EpisodeInfo } from "@/utils/mediaAdapter";
import { buildThumbnailUrl } from "@/utils/mediaUrlBuilder";

interface EpisodeListProps {
  episodes: EpisodeInfo[];
  selectedEpisode: number;
  onSelect: (episode: number) => void;
  onPlay?: (episode: number) => void;
  isAlbum?: boolean;
}

const EPISODES_PER_PAGE = 6;

/**
 * 集数列表组件 - 横向卡片展示每一集的详细信息（懒加载）
 */
export function EpisodeList({
  episodes,
  selectedEpisode,
  onSelect,
  onPlay,
  isAlbum = false,
}: EpisodeListProps) {
  const t = useTranslations("detail");
  const [displayCount, setDisplayCount] = useState(EPISODES_PER_PAGE);
  const [isLoading, setIsLoading] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  // 排序后的集数列表
  const sortedEpisodes = useMemo(() => {
    return [...episodes].sort((a, b) => a.num - b.num);
  }, [episodes]);

  // 显示的集数（懒加载）
  const displayEpisodes = sortedEpisodes.slice(0, displayCount);
  const hasMore = displayCount < sortedEpisodes.length;

  // 加载更多
  const loadMore = useCallback(() => {
    if (isLoading || !hasMore) return;
    setIsLoading(true);
    setTimeout(() => {
      setDisplayCount((prev) => Math.min(prev + EPISODES_PER_PAGE, sortedEpisodes.length));
      setIsLoading(false);
    }, 150);
  }, [isLoading, hasMore, sortedEpisodes.length]);

  // 滚动加载
  const handleScroll = useCallback(() => {
    const container = containerRef.current;
    if (!container || isLoading || !hasMore) return;

    const { scrollTop, scrollHeight, clientHeight } = container;
    // 距离底部 50px 时加载更多
    if (scrollHeight - scrollTop - clientHeight < 50) {
      loadMore();
    }
  }, [isLoading, hasMore, loadMore]);

  // 格式化时长
  const formatDuration = (seconds?: number) => {
    if (!seconds) return null;
    const mins = Math.floor(seconds / 60);
    const secs = seconds % 60;
    return `${mins}:${secs.toString().padStart(2, "0")}`;
  };

  // 格式化播放次数
  const formatViews = (views?: number) => {
    if (!views) return null;
    if (views >= 10000) {
      return `${(views / 10000).toFixed(1)}万`;
    }
    return views.toLocaleString();
  };

  if (episodes.length === 0) return null;

  return (
    <div className="space-y-3">
      <h4 className="text-sm font-medium text-gray-700 dark:text-gray-300">
        {t("selectEpisode")}
      </h4>

      {/* 集数卡片列表 */}
      <div
        ref={containerRef}
        onScroll={handleScroll}
        className="space-y-2 max-h-80 overflow-y-auto scrollbar-thin pr-1"
      >
        {displayEpisodes.map((ep) => {
          const isSelected = ep.num === selectedEpisode;
          // 只有当 ep.thumbnail 存在时才构建缩略图URL
          const thumbnailUrl = ep.thumbnail ? buildThumbnailUrl(ep.thumbnail) : null;

          return (
            <div
              key={ep.id}
              className={`
                flex gap-3 p-2 rounded-xl cursor-pointer
                transition-all duration-200
                ${
                  isSelected
                    ? "bg-gradient-to-r from-purple-500/10 to-red-500/10 border-2 border-purple-500/50"
                    : "bg-gray-50 dark:bg-gray-700/50 hover:bg-gray-100 dark:hover:bg-gray-700 border-2 border-transparent"
                }
              `}
            >
              {/* 缩略图/占位符 - 点击播放 */}
              <div
                onClick={(e) => {
                  e.stopPropagation();
                  onSelect(ep.num);
                  onPlay?.(ep.num);
                }}
                className="relative w-32 h-20 flex-shrink-0 rounded-lg overflow-hidden bg-gradient-to-br from-purple-500/20 to-pink-500/20 dark:from-purple-500/30 dark:to-pink-500/30 group/thumb cursor-pointer"
              >
                {thumbnailUrl ? (
                  <Image
                    src={thumbnailUrl}
                    alt={ep.title || `${isAlbum ? "Track" : "Episode"} ${ep.num}`}
                    fill
                    className="object-cover"
                    sizes="128px"
                    onError={(e) => {
                      // 图片加载失败时显示占位符
                      (e.target as HTMLImageElement).style.display = "none";
                    }}
                  />
                ) : (
                  <div className="w-full h-full flex flex-col items-center justify-center gap-1">
                    <Film className="w-8 h-8 text-purple-500 dark:text-purple-400" />
                    <span className="text-xs font-medium text-purple-600 dark:text-purple-300">
                      EP{String(ep.num).padStart(2, "0")}
                    </span>
                  </div>
                )}

                {/* 集数徽章 */}
                <div
                  className={`
                    absolute top-1 left-1 px-2 py-0.5 rounded text-xs font-bold
                    ${
                      isSelected
                        ? "bg-purple-500 text-white"
                        : "bg-black/60 text-white"
                    }
                  `}
                >
                  {String(ep.num).padStart(2, "0")}
                </div>

                {/* 时长徽章 */}
                {ep.duration && (
                  <div className="absolute bottom-1 right-1 px-1.5 py-0.5 rounded text-xs bg-black/60 text-white flex items-center gap-1">
                    <Clock className="w-3 h-3" />
                    {formatDuration(ep.duration)}
                  </div>
                )}

                {/* 播放图标 - 悬停或选中时显示 */}
                <div className={`
                  absolute inset-0 flex items-center justify-center
                  transition-opacity duration-200
                  ${isSelected ? "bg-black/40" : "bg-black/0 group-hover/thumb:bg-black/40"}
                `}>
                  <Play className={`
                    w-8 h-8 text-white fill-white
                    transition-opacity duration-200
                    ${isSelected ? "opacity-100" : "opacity-0 group-hover/thumb:opacity-100"}
                  `} />
                </div>
              </div>

              {/* 文字信息 - 点击选择 */}
              <div
                onClick={() => onSelect(ep.num)}
                className="flex-1 min-w-0 py-0.5"
              >
                {/* 标题 */}
                <h5
                  className={`
                    text-sm font-medium line-clamp-1 mb-1
                    ${
                      isSelected
                        ? "text-purple-600 dark:text-purple-400"
                        : "text-gray-800 dark:text-gray-200"
                    }
                  `}
                >
                  {ep.title ||
                    (isAlbum
                      ? t("track", { num: ep.num })
                      : t("episode", { num: ep.num }))}
                </h5>

                {/* 描述 */}
                {ep.description && (
                  <p className="text-xs text-gray-500 dark:text-gray-400 line-clamp-2 mb-1">
                    {ep.description}
                  </p>
                )}

                {/* 元信息 */}
                <div className="flex items-center gap-3 text-xs text-gray-400 dark:text-gray-500">
                  {ep.airDate && <span>{ep.airDate}</span>}
                  {ep.viewCount !== undefined && ep.viewCount > 0 && (
                    <span className="flex items-center gap-1">
                      <Eye className="w-3 h-3" />
                      {formatViews(ep.viewCount)}
                    </span>
                  )}
                </div>
              </div>
            </div>
          );
        })}
      </div>

      {/* 加载指示器 */}
      {hasMore && (
        <div className="flex items-center justify-center py-3">
          {isLoading ? (
            <Loader2 className="w-5 h-5 text-purple-500 animate-spin" />
          ) : (
            <span className="text-xs text-gray-400">↓ 下滑加载更多</span>
          )}
        </div>
      )}
    </div>
  );
}

export default EpisodeList;
