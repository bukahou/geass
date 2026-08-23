"use client";

import { useEffect, useMemo, useRef } from "react";
import { useTranslations } from "next-intl";
import { Play } from "lucide-react";
import type { EpisodeInfo } from "@/utils/mediaAdapter";

interface EpisodeListProps {
  episodes: EpisodeInfo[];
  selectedEpisode: number;
  onSelect: (episode: number) => void;
  onPlay?: (episode: number) => void;
  isAlbum?: boolean;
}

/**
 * 选集网格 (紧凑版): 每集一枚「编号 + 标题」chip。
 *
 * 旧版是每集一张 128×80 缩略图大卡 + 假懒加载, 但详情链路的分集数据只有
 * id / num / title —— 缩略图、简介、时长、播放数从来没有数据源, 卡片 90% 是占位符,
 * 三集就把弹窗底部的收藏 / 播放按钮顶出屏幕。
 *
 * 只有 anime 有真实分集标题; drama / threed / clip / movie 的 title 是空或纯数字,
 * 这时自动退化为纯编号网格 (列数更多), 与 iOS AnimeDetailView 的 5 列编号网格一致。
 *
 * 交互: 点 chip = 选中 (与底部「立即播放」联动); chip 右侧的 ▶ = 直接播该集。
 */
export function EpisodeList({
  episodes,
  selectedEpisode,
  onSelect,
  onPlay,
  isAlbum = false,
}: EpisodeListProps) {
  const t = useTranslations("detail");
  const selectedRef = useRef<HTMLDivElement>(null);

  const sortedEpisodes = useMemo(() => [...episodes].sort((a, b) => a.num - b.num), [episodes]);

  // 有没有值得展示的标题: 空 / 纯数字 / 等于集号 都算没有
  const hasTitles = useMemo(
    () => sortedEpisodes.some((ep) => ep.title && !/^\d+$/.test(ep.title.trim())),
    [sortedEpisodes]
  );

  // 打开弹窗时把选中集 (如续播位置) 滚进视野
  useEffect(() => {
    selectedRef.current?.scrollIntoView({ block: "nearest" });
  }, [selectedEpisode]);

  if (episodes.length === 0) return null;

  const fallbackTitle = (num: number) => (isAlbum ? t("track", { num }) : t("episode", { num }));

  return (
    <div className="space-y-2">
      <h4 className="text-sm font-medium text-gray-700 dark:text-gray-300">
        {t("selectEpisode")}
        <span className="ml-1.5 text-gray-400 dark:text-gray-500 tabular-nums">{sortedEpisodes.length}</span>
      </h4>

      <div
        className={`grid gap-2 max-h-48 overflow-y-auto scrollbar-thin pr-1 ${
          hasTitles ? "grid-cols-2 sm:grid-cols-3" : "grid-cols-4 sm:grid-cols-6"
        }`}
      >
        {sortedEpisodes.map((ep) => {
          const isSelected = ep.num === selectedEpisode;
          const num = String(ep.num).padStart(2, "0");
          const title = hasTitles ? ep.title || fallbackTitle(ep.num) : "";

          return (
            <div
              key={ep.id}
              ref={isSelected ? selectedRef : undefined}
              onClick={() => onSelect(ep.num)}
              title={ep.title || fallbackTitle(ep.num)}
              className={`group/ep relative flex items-center gap-2 h-9 px-2.5 rounded-lg cursor-pointer select-none
                          text-sm transition-colors duration-150
                          ${
                            isSelected
                              ? "bg-violet-500/15 text-violet-600 dark:text-violet-300 ring-1 ring-violet-500/50"
                              : "bg-gray-100 dark:bg-gray-700/60 text-gray-700 dark:text-gray-300 hover:bg-gray-200 dark:hover:bg-gray-700"
                          }
                          ${hasTitles ? "" : "justify-center"}`}
            >
              <span className={`font-mono tabular-nums ${isSelected ? "font-semibold" : "text-gray-500 dark:text-gray-400"}`}>
                {num}
              </span>
              {hasTitles && <span className="flex-1 min-w-0 truncate">{title}</span>}

              {/* 直接播放: hover 或选中时显示; 纯编号模式下放右上角不挤占编号 */}
              {onPlay && (
                <button
                  onClick={(e) => {
                    e.stopPropagation();
                    onSelect(ep.num);
                    onPlay(ep.num);
                  }}
                  aria-label={`${t("play")} ${num}`}
                  className={`shrink-0 rounded-md p-0.5 text-violet-500 transition-opacity
                              ${hasTitles ? "" : "absolute top-0.5 right-0.5"}
                              ${isSelected ? "opacity-100" : "opacity-0 group-hover/ep:opacity-100"}`}
                >
                  <Play className="w-3.5 h-3.5 fill-current" />
                </button>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}

export default EpisodeList;
