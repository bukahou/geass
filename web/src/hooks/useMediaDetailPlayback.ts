"use client";

/**
 * 详情弹窗 + 播放跳转的共享逻辑 (首页各 shelf / 继续观看用)。
 * 与 MediaListPage 内联实现同语义: config.fetchDetail → 弹窗; 播放前查进度带 startTime 续播。
 */
import { useState, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { usePlayerStore } from "@/store/playerStore";
import { useHistoryStore } from "@/store/historyStore";
import { useAuthStore } from "@/store/authStore";
import type { MediaResourceConfig } from "@/config/mediaResourceTypes";
import type { MediaItemBase } from "@/utils/mediaAdapter";
import type { MediaType } from "@/api/favorites";

const noTagNames = () => [] as string[];

export function useMediaDetailPlayback() {
  const router = useRouter();
  const { isAuthenticated } = useAuthStore();

  const [selectedItem, setSelectedItem] = useState<MediaItemBase | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);
  const episodeUrlsRef = useRef<Map<number, string>>(new Map());
  const activeConfigRef = useRef<MediaResourceConfig | null>(null);

  const openDetail = useCallback(
    async (
      config: MediaResourceConfig,
      id: number,
      tagNames: (ids: number[]) => string[] = noTagNames
    ) => {
    try {
      const detail = await config.fetchDetail(id, tagNames);
      activeConfigRef.current = config;
      episodeUrlsRef.current = detail.episodeUrls;
      setSelectedItem(detail.item);
      setIsDetailOpen(true);
    } catch (error) {
      console.error(`Fetch ${config.key} detail failed:`, error);
    }
    },
    []
  );

  const closeDetail = useCallback(() => {
    setIsDetailOpen(false);
    setSelectedItem(null);
  }, []);

  const handlePlay = useCallback(
    async (item: MediaItemBase, episode: number) => {
      const urls = episodeUrlsRef.current;
      usePlayerStore.getState().setEpisodeUrls(urls);
      activeConfigRef.current?.incrementView(item.id).catch(() => {});

      const params = new URLSearchParams({
        title: item.title,
        subtitle: item.subtitle || "",
        url: urls.get(episode) || "",
        episodes: item.totalEpisodes.toString(),
        ep: episode.toString(),
        type: item.itemType,
        id: item.id.toString(),
      });

      if (isAuthenticated) {
        try {
          const progress = await useHistoryStore
            .getState()
            .fetchProgress(item.itemType as MediaType, item.id, episode);
          if (progress && progress.watchDuration > 5 && !progress.isCompleted) {
            params.set("startTime", String(progress.watchDuration));
          }
        } catch {
          // 进度查询失败不阻塞播放
        }
      }

      router.push(`/player?${params.toString()}`);
    },
    [router, isAuthenticated]
  );

  return { selectedItem, isDetailOpen, openDetail, closeDetail, handlePlay };
}
