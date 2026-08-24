"use client";

import { useState, useCallback, useEffect, useRef, Suspense } from "react";
import { useSearchParams, useRouter } from "next/navigation";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { ArrowLeft, List, Heart, AlertTriangle } from "lucide-react";
import { VideoPlayer, type VideoPlayerRef } from "@/components/player";
import { EpisodeSelector } from "@/components/media";
import { useAuthStore } from "@/store/authStore";
import { useFavoriteStore, useIsFavorited } from "@/store/favoriteStore";
import { useHistoryStore } from "@/store/historyStore";
import { usePlayerStore } from "@/store/playerStore";
import type { MediaType } from "@/api/favorites";

// 进度保存间隔 (毫秒)
const PROGRESS_SAVE_INTERVAL = 10000;

function PlayerContent() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const t = useTranslations("player");
  const { isAuthenticated } = useAuthStore();

  // 从 URL 参数获取播放信息
  const videoUrl = searchParams.get("url") || "";
  const title = searchParams.get("title") || "";
  const subtitle = searchParams.get("subtitle") || "";
  const folderUrl = searchParams.get("folder") || "";
  const totalEpisodes = parseInt(searchParams.get("episodes") || "1", 10);
  const initialEpisode = parseInt(searchParams.get("ep") || "1", 10);
  const format = searchParams.get("format") as "hls" | "mp4" | "mkv" | null;
  const mediaType = (searchParams.get("type") || "anime") as MediaType;
  const mediaId = searchParams.get("id") || "";
  const startTime = parseFloat(searchParams.get("startTime") || "0");

  // 播放器 ref
  const playerRef = useRef<VideoPlayerRef>(null);
  // 播放失败态 (hls/网络错误浮出明确 UI, 换源/换集自动清除)
  const [playError, setPlayError] = useState<string | null>(null);
  const progressSaveTimerRef = useRef<NodeJS.Timeout | null>(null);
  const hasRecordedStartRef = useRef(false);

  const [currentEpisode, setCurrentEpisode] = useState(initialEpisode);
  const [currentVideoUrl, setCurrentVideoUrl] = useState(videoUrl);
  const [showEpisodes, setShowEpisodes] = useState(false);

  // 收藏状态 - 使用 store
  const { toggle: toggleFavorite } = useFavoriteStore();
  const isFavorited = useIsFavorited(mediaType, mediaId ? parseInt(mediaId, 10) : 0);

  // 历史记录 store
  const { recordPlayStart, saveProgress } = useHistoryStore();

  // 初始化视频 URL
  useEffect(() => {
    if (videoUrl) {
      setCurrentVideoUrl(videoUrl);
    } else {
      // 不再回退到前端拼接: 那条路径的 base 是相对的 "/media", 在 CF Pages 静态部署下
      // 会解析成 geassv3.bukahou.com/media/... = 404 而不是 CDN —— 给个坏地址比直接失败更难排查。
      console.error("[player] 缺少后端提供的播放 URL", { mediaType, mediaId, episode: currentEpisode });
    }
  }, [videoUrl, currentEpisode, mediaType, mediaId]);

  // 记录播放开始
  useEffect(() => {
    if (isAuthenticated && mediaId && !hasRecordedStartRef.current) {
      hasRecordedStartRef.current = true;
      recordPlayStart(mediaType, parseInt(mediaId, 10), currentEpisode);
    }
  }, [isAuthenticated, mediaId, mediaType, currentEpisode, recordPlayStart]);

  // 保存播放进度
  const saveCurrentProgress = useCallback(() => {
    if (!isAuthenticated || !mediaId || !playerRef.current) return;

    const currentTime = playerRef.current.getCurrentTime();
    const duration = playerRef.current.getDuration();

    if (duration > 0 && currentTime > 0) {
      saveProgress(
        mediaType,
        parseInt(mediaId, 10),
        currentTime,
        duration,
        currentEpisode
      );
    }
  }, [isAuthenticated, mediaId, mediaType, currentEpisode, saveProgress]);

  // 设置进度保存定时器
  useEffect(() => {
    if (isAuthenticated && mediaId) {
      progressSaveTimerRef.current = setInterval(
        saveCurrentProgress,
        PROGRESS_SAVE_INTERVAL
      );
    }

    return () => {
      // 清理定时器
      if (progressSaveTimerRef.current) {
        clearInterval(progressSaveTimerRef.current);
        progressSaveTimerRef.current = null;
      }
      // 离开时保存一次进度
      saveCurrentProgress();
    };
  }, [isAuthenticated, mediaId, saveCurrentProgress]);

  // 换源自动清除失败态
  useEffect(() => {
    setPlayError(null);
  }, [currentVideoUrl]);

  // 视频加载完成后跳转到上次播放位置
  const handleVideoLoaded = useCallback(() => {
    if (startTime > 0 && playerRef.current) {
      playerRef.current.seek(startTime);
    }
  }, [startTime]);

  // 切换集数
  const handleEpisodeChange = useCallback(
    (episode: number) => {
      // 切换集数前保存当前进度
      saveCurrentProgress();

      setCurrentEpisode(episode);
      // 新 BFF 资源: 每集完整 URL 来自 playerStore; 旧资源回退 folder+format 拼接
      const storeUrl = usePlayerStore.getState().getEpisodeUrl(episode);
      if (storeUrl) {
        setCurrentVideoUrl(storeUrl);
      } else {
        // 每集完整 URL 由 playerStore 提供 (来自后端 detail)。取不到就是真出问题了,
        // 前端拼接兜底已移除 —— 理由同上方 useEffect。
        console.error("[player] playerStore 中缺少该集的播放 URL", { mediaType, mediaId, episode });
      }
      setShowEpisodes(false);

      // 重置记录标记，以便记录新集数的播放开始
      hasRecordedStartRef.current = false;

      // 更新 URL 参数 (移除 startTime，新集数从头开始)
      const params = new URLSearchParams(searchParams.toString());
      params.set("ep", episode.toString());
      params.delete("startTime");
      if (storeUrl) params.set("url", storeUrl);
      router.replace(`/player?${params.toString()}`, { scroll: false });
    },
    [folderUrl, format, router, searchParams, saveCurrentProgress]
  );

  // 播放结束自动下一集
  const handleVideoEnded = useCallback(() => {
    if (currentEpisode < totalEpisodes) {
      handleEpisodeChange(currentEpisode + 1);
    }
  }, [currentEpisode, totalEpisodes, handleEpisodeChange]);

  // 收藏
  const handleFavorite = useCallback(async () => {
    if (!isAuthenticated) {
      // TODO: 弹出登录框
      return;
    }
    if (!mediaId) return;

    try {
      await toggleFavorite(mediaType, parseInt(mediaId, 10));
    } catch (error) {
      console.error("Toggle favorite failed:", error);
    }
  }, [isAuthenticated, mediaId, mediaType, toggleFavorite]);

  if (!currentVideoUrl && !folderUrl) {
    return (
      <div className="min-h-screen bg-black flex items-center justify-center">
        <div className="text-center text-white">
          <p className="text-xl mb-4">{t("noVideo")}</p>
          <Link
            href="/"
            className="text-purple-400 hover:text-purple-300 underline"
          >
            {t("backHome")}
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="h-screen bg-black flex flex-col">
      {/* 顶部栏 */}
      <div className="flex items-center justify-between px-4 py-3 bg-black/80 backdrop-blur-sm">
        <div className="flex items-center gap-4">
          <button
            onClick={() => router.back()}
            className="p-2 rounded-full hover:bg-white/10 transition-colors"
            title={t("back")}
          >
            <ArrowLeft className="w-5 h-5 text-white" />
          </button>
          <div>
            <h1 className="text-white font-medium line-clamp-1">{title}</h1>
            {subtitle && (
              <p className="text-sm text-gray-400 line-clamp-1">{subtitle}</p>
            )}
          </div>
        </div>

        <div className="flex items-center gap-2">
          {/* 收藏按钮 */}
          <button
            onClick={handleFavorite}
            className={`p-2 rounded-full transition-colors ${
              isFavorited
                ? "text-red-500 hover:bg-red-500/20"
                : "text-white hover:bg-white/10"
            }`}
            title={isFavorited ? t("favorited") : t("favorite")}
          >
            <Heart className={`w-5 h-5 ${isFavorited ? "fill-current" : ""}`} />
          </button>

          {/* 剧集列表按钮 */}
          {totalEpisodes > 1 && (
            <button
              onClick={() => setShowEpisodes(!showEpisodes)}
              className="p-2 rounded-full hover:bg-white/10 transition-colors text-white"
              title={t("episodes")}
            >
              <List className="w-5 h-5" />
            </button>
          )}
        </div>
      </div>

      {/* 主要内容区 */}
      <div className="flex-1 flex min-h-0">
        {/* 播放器 */}
        <div className="flex-1 relative min-w-0">
          <VideoPlayer
            ref={playerRef}
            src={currentVideoUrl}
            title={
              totalEpisodes > 1
                ? `${title} - ${t("episode", { num: currentEpisode })}`
                : title
            }
            autoPlay
            onEnded={handleVideoEnded}
            onLoadedData={handleVideoLoaded}
            onError={(e) => setPlayError(e.message || "unknown")}
            className="w-full h-full"
          />

          {/* 播放失败浮层 (≈ iOS FullScreenPlayerView 失败态) */}
          {playError && (
            <div className="absolute inset-0 z-20 flex flex-col items-center justify-center gap-3 bg-black/80">
              <AlertTriangle className="w-10 h-10 text-yellow-400" />
              <p className="text-white font-medium">{t("playFailed")}</p>
              <p className="text-white/60 text-xs max-w-sm text-center px-6">{playError}</p>
              <button
                onClick={() => {
                  setPlayError(null);
                  playerRef.current?.play?.();
                }}
                className="mt-2 px-5 py-2 rounded-full bg-violet-600 hover:bg-violet-500 text-white text-sm transition-colors"
              >
                {t("retry")}
              </button>
            </div>
          )}
        </div>

        {/* 剧集侧边栏 */}
        {showEpisodes && totalEpisodes > 1 && (
          <div className="w-64 bg-gray-900 border-l border-gray-800 p-4 overflow-y-auto">
            <h3 className="text-white font-medium mb-4">{t("selectEpisode")}</h3>
            <div className="space-y-2">
              {Array.from({ length: totalEpisodes }, (_, i) => i + 1).map(
                (ep) => (
                  <button
                    key={ep}
                    onClick={() => handleEpisodeChange(ep)}
                    className={`
                      w-full px-4 py-3 rounded-lg text-left transition-colors
                      ${
                        ep === currentEpisode
                          ? "bg-gradient-to-r from-purple-500 to-red-500 text-white"
                          : "bg-gray-800 text-gray-300 hover:bg-gray-700"
                      }
                    `}
                  >
                    {t("episode", { num: ep })}
                  </button>
                )
              )}
            </div>
          </div>
        )}
      </div>

      {/* 移动端剧集选择 (底部) */}
      {showEpisodes && totalEpisodes > 1 && (
        <div className="md:hidden fixed inset-0 z-50 bg-black/80" onClick={() => setShowEpisodes(false)}>
          <div
            className="absolute bottom-0 left-0 right-0 bg-gray-900 rounded-t-2xl p-4 max-h-[60vh] overflow-y-auto"
            onClick={(e) => e.stopPropagation()}
          >
            <h3 className="text-white font-medium mb-4">{t("selectEpisode")}</h3>
            <EpisodeSelector
              totalEpisodes={totalEpisodes}
              selectedEpisode={currentEpisode}
              onSelect={handleEpisodeChange}
            />
          </div>
        </div>
      )}
    </div>
  );
}

export default function PlayerPage() {
  return (
    <Suspense
      fallback={
        <div className="min-h-screen bg-black flex items-center justify-center">
          <div className="w-12 h-12 border-4 border-white/30 border-t-white rounded-full animate-spin" />
        </div>
      }
    >
      <PlayerContent />
    </Suspense>
  );
}
