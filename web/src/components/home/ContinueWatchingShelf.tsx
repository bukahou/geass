"use client";

/**
 * 首页"继续观看"横滑架: 最近历史 + 进度条, 点击直接续播 (带 startTime)。
 * 数据源 = 历史列表 (含 mediaInfo + 进度); 播放解析复用 mediaResources 配置。
 */
import Image from "next/image";
import { useEffect, useState, useCallback } from "react";
import { useRouter } from "next/navigation";
import { Play } from "lucide-react";
import { useLocale } from "next-intl";
import { getHistoryList, type History } from "@/api/history";
import { mediaResources } from "@/config/mediaResources";
import { usePlayerStore } from "@/store/playerStore";
import { useAuthStore } from "@/store/authStore";
import { buildCoverUrl } from "@/utils/media-url";
import type { MediaType } from "@/types/media";

/** 后端 mediaType → mediaResources 配置 key */
const RESOURCE_KEY: Record<string, keyof typeof mediaResources> = {
  anime: "anime",
  drama: "drama",
  av: "av",
  ura_anime: "uraAnime",
  threed: "threed",
  clip: "clip",
  movie: "movie",
};

export function ContinueWatchingShelf() {
  const router = useRouter();
  const locale = useLocale();
  const zh = locale === "zh";
  const { isAuthenticated } = useAuthStore();
  const [items, setItems] = useState<History[]>([]);

  useEffect(() => {
    if (!isAuthenticated) {
      setItems([]);
      return;
    }
    // 窗口取 40 条而非一屏的 12: 过滤在前端做 (后端 list 无 "未看完" 筛选),
    // 若只取 12 条而最近 12 条恰好都看完了, 架子会整个消失 —— 即使第 13 条是看了一半的。
    getHistoryList({ page: 1, pageSize: 40 })
      .then((page) => {
        // 只保留未看完且有可续进度的; 同一媒体多条历史只留最新一条 (列表已按最近排序)
        const seen = new Set<string>();
        const filtered = (page.list ?? []).filter((h) => {
          if (h.isCompleted || (h.watchDuration ?? 0) <= 5 || !RESOURCE_KEY[h.mediaType]) return false;
          const mediaKey = `${h.mediaType}-${h.mediaId}-${h.episode ?? 0}`;
          if (seen.has(mediaKey)) return false;
          seen.add(mediaKey);
          return true;
        });
        setItems(filtered.slice(0, 12));
      })
      .catch(console.error);
  }, [isAuthenticated]);

  // 续播: 详情解析拿分集 URL → 直接跳 player 并带 startTime
  const resume = useCallback(
    async (h: History) => {
      const config = mediaResources[RESOURCE_KEY[h.mediaType]];
      try {
        const detail = await config.fetchDetail(h.mediaId, () => []);
        usePlayerStore.getState().setEpisodeUrls(detail.episodeUrls);
        config.incrementView(h.mediaId).catch(() => {});
        const episode = h.episode || 1;
        const params = new URLSearchParams({
          title: detail.item.title,
          subtitle: detail.item.subtitle || "",
          url: detail.episodeUrls.get(episode) || "",
          episodes: detail.item.totalEpisodes.toString(),
          ep: episode.toString(),
          type: detail.item.itemType,
          id: h.mediaId.toString(),
          startTime: String(h.watchDuration ?? 0),
        });
        router.push(`/player?${params.toString()}`);
      } catch (error) {
        console.error("Resume playback failed:", error);
      }
    },
    [router]
  );

  if (!isAuthenticated || items.length === 0) return null;

  return (
    <section className="space-y-3">
      <h2 className="text-lg font-semibold text-white">{zh ? "继续观看" : "続きを見る"}</h2>
      <div className="flex gap-4 overflow-x-auto pb-2 scrollbar-none">
        {items.map((h) => {
          const percent = Math.min(100, Math.max(0, h.progressPercent ?? 0));
          return (
            <button
              key={h.id}
              onClick={() => resume(h)}
              className="group shrink-0 w-56 text-left"
            >
              <div className="relative aspect-video rounded-lg overflow-hidden bg-neutral-900">
                <Image
                  src={buildCoverUrl(h.mediaInfo?.coverUrl, h.mediaType as MediaType)}
                  alt={h.mediaInfo?.title ?? ""}
                  fill
                  className="object-cover transition-transform duration-500 group-hover:scale-105"
                  sizes="224px"
                />
                <div className="absolute inset-0 bg-black/25 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center">
                  <Play className="w-9 h-9 text-white fill-white drop-shadow" />
                </div>
                {/* 进度条 */}
                <div className="absolute bottom-0 left-0 right-0 h-1 bg-white/20">
                  <div className="h-full bg-violet-500" style={{ width: `${percent}%` }} />
                </div>
              </div>
              <p className="mt-1.5 text-sm text-neutral-300 line-clamp-1">
                {h.mediaInfo?.title ?? `ID: ${h.mediaId}`}
                {h.episode && h.episode > 1 ? ` · EP${h.episode}` : ""}
              </p>
            </button>
          );
        })}
      </div>
    </section>
  );
}
