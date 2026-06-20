"use client";

import { useState, useEffect, useCallback } from "react";
import Image from "next/image";
import { useTranslations, useLocale } from "next-intl";
import {
  X,
  Play,
  Heart,
  Calendar,
  Eye,
  Tag,
} from "lucide-react";
import { EpisodeSelector } from "./EpisodeSelector";
import { EpisodeList } from "./EpisodeList";
import { useAuthStore } from "@/store/authStore";
import { useFavoriteStore } from "@/store/favoriteStore";
import { checkFavorite, type MediaType } from "@/api/favorites";
import { LoginModal, RegisterModal } from "@/components/auth";
import type { MediaItemBase } from "@/utils/mediaAdapter";
import { buildImageUrl, buildEpisodeUrl } from "@/utils/mediaUrlBuilder";

interface MediaDetailModalProps {
  item: MediaItemBase | null;
  isOpen: boolean;
  onClose: () => void;
  onPlay?: (item: MediaItemBase, episode: number) => void;
}

export function MediaDetailModal({
  item,
  isOpen,
  onClose,
  onPlay,
}: MediaDetailModalProps) {
  const locale = useLocale();
  const t = useTranslations("detail");
  const tAuth = useTranslations("auth");

  const { isAuthenticated } = useAuthStore();
  const { toggle, isFavorited, setFavorited, isLoading: isFavoriteLoading } = useFavoriteStore();

  const [selectedEpisode, setSelectedEpisode] = useState(1);
  const [showLoginModal, setShowLoginModal] = useState(false);
  const [showRegisterModal, setShowRegisterModal] = useState(false);

  // 当前项目的收藏状态
  const currentFavorited = item ? isFavorited(item.itemType as MediaType, item.id) : false;

  // 重置选中集数
  useEffect(() => {
    if (isOpen && item) {
      setSelectedEpisode(1);
    }
  }, [isOpen, item]);

  // 打开弹窗时检查收藏状态
  useEffect(() => {
    if (isOpen && item && isAuthenticated) {
      const mediaType = item.itemType as MediaType;
      checkFavorite({ mediaType, mediaId: item.id })
        .then((status) => {
          // 新 BFF 返回裸 FavoriteStatus {isFavorited}
          setFavorited(mediaType, item.id, status.isFavorited);
        })
        .catch((err) => console.error("Check favorite failed:", err));
    }
  }, [isOpen, item, isAuthenticated, setFavorited]);

  // ESC 关闭
  useEffect(() => {
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === "Escape" && isOpen) {
        onClose();
      }
    };
    window.addEventListener("keydown", handleEsc);
    return () => window.removeEventListener("keydown", handleEsc);
  }, [isOpen, onClose]);

  // 阻止背景滚动
  useEffect(() => {
    if (isOpen) {
      document.body.style.overflow = "hidden";
    } else {
      document.body.style.overflow = "";
    }
    return () => {
      document.body.style.overflow = "";
    };
  }, [isOpen]);

  // 格式化数字
  const formatNumber = useCallback(
    (num: number) => {
      if (num >= 10000) {
        return `${(num / 10000).toFixed(1)}${locale === "zh" ? "万" : "万"}`;
      }
      return num.toLocaleString();
    },
    [locale]
  );

  // 处理收藏点击
  const handleFavoriteClick = useCallback(async () => {
    if (!isAuthenticated) {
      setShowLoginModal(true);
      return;
    }
    if (!item) return;

    try {
      await toggle(item.itemType as MediaType, item.id);
    } catch (error) {
      console.error("Toggle favorite failed:", error);
    }
  }, [isAuthenticated, item, toggle]);

  // 处理播放点击（指定集数）
  const handlePlayEpisode = useCallback((episodeNum: number) => {
    if (!item) return;

    if (onPlay) {
      onPlay(item, episodeNum);
    } else {
      // 默认行为：在新窗口打开视频
      const videoUrl = buildEpisodeUrl(
        item.folderURL,
        episodeNum,
        item.mediaFormat
      );
      window.open(videoUrl, "_blank");
    }

    onClose();
  }, [item, onPlay, onClose]);

  // 处理播放点击（当前选中集数）
  const handlePlayClick = useCallback(() => {
    handlePlayEpisode(selectedEpisode);
  }, [selectedEpisode, handlePlayEpisode]);

  // 切换登录/注册
  const handleSwitchToLogin = useCallback(() => {
    setShowRegisterModal(false);
    setShowLoginModal(true);
  }, []);

  const handleSwitchToRegister = useCallback(() => {
    setShowLoginModal(false);
    setShowRegisterModal(true);
  }, []);

  const handleCloseAuthModals = useCallback(() => {
    setShowLoginModal(false);
    setShowRegisterModal(false);
  }, []);

  if (!isOpen || !item) return null;

  const imageUrl = buildImageUrl(item.imageURL);
  const displayTitle = locale === "zh" ? item.title : item.subtitle || item.title;
  const displaySubtitle = locale === "zh" ? item.subtitle : item.title;

  return (
    <>
      {/* 遮罩 */}
      <div
        className="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm
                   animate-in fade-in duration-300"
        onClick={onClose}
      />

      {/* 弹窗内容 */}
      <div
        className="fixed inset-4 sm:inset-auto sm:left-1/2 sm:top-1/2 sm:-translate-x-1/2 sm:-translate-y-1/2
                   z-50 w-auto sm:w-full sm:max-w-xl
                   max-h-[90vh] overflow-y-auto
                   bg-white dark:bg-gray-800 rounded-2xl shadow-2xl
                   animate-in fade-in zoom-in-95 slide-in-from-bottom-4 duration-300"
        onClick={(e) => e.stopPropagation()}
      >
        {/* 关闭按钮 */}
        <button
          onClick={onClose}
          className="absolute top-4 right-4 z-10 p-2 rounded-full
                     bg-black/20 hover:bg-black/40 dark:bg-white/20 dark:hover:bg-white/40
                     text-white dark:text-gray-200 transition-colors"
          title={t("close")}
        >
          <X className="w-5 h-5" />
        </button>

        {/* 头部区域 */}
        <div className="flex flex-col sm:flex-row gap-4 p-6 pb-4">
          {/* 封面图 */}
          <div className="relative w-full sm:w-40 aspect-[3/4] sm:aspect-auto sm:h-56 flex-shrink-0 rounded-xl overflow-hidden shadow-lg">
            <Image
              src={imageUrl}
              alt={displayTitle}
              fill
              className="object-cover"
              sizes="(max-width: 640px) 100vw, 160px"
            />
          </div>

          {/* 元信息 */}
          <div className="flex-1 min-w-0">
            {/* 标题 */}
            <h2 className="text-xl sm:text-2xl font-bold text-gray-900 dark:text-gray-100 mb-1 line-clamp-2">
              {displayTitle}
            </h2>

            {/* 副标题 */}
            {displaySubtitle && displaySubtitle !== displayTitle && (
              <p className="text-sm text-gray-500 dark:text-gray-400 mb-3 line-clamp-1">
                {displaySubtitle}
              </p>
            )}

            {/* 发布日期和类型 */}
            <div className="flex flex-wrap items-center gap-3 text-sm text-gray-600 dark:text-gray-400 mb-3">
              {item.releaseDate && (
                <span className="flex items-center gap-1">
                  <Calendar className="w-4 h-4" />
                  {item.releaseDate}
                </span>
              )}
              {item.category && (
                <span className="flex items-center gap-1">
                  <Tag className="w-4 h-4" />
                  {item.category}
                </span>
              )}
            </div>

            {/* 统计数据 */}
            <div className="flex items-center gap-4 text-sm">
              <span className="flex items-center gap-1.5 text-gray-600 dark:text-gray-400">
                <Eye className="w-4 h-4" />
                {t("views", { count: formatNumber(item.viewCount) })}
              </span>
              <span className="flex items-center gap-1.5 text-gray-600 dark:text-gray-400">
                <Heart className="w-4 h-4" />
                {t("favorites", { count: formatNumber(item.favoriteCount) })}
              </span>
            </div>

            {/* 标签 */}
            {item.tags && item.tags.length > 0 && (
              <div className="flex flex-wrap gap-2 mt-3">
                {item.tags.slice(0, 5).map((tag, index) => {
                  // 根据媒体类型选择标签颜色
                  const tagColorClass = {
                    anime: "bg-violet-100/80 dark:bg-violet-900/20 text-violet-700 dark:text-violet-300",
                    av: "bg-sky-100/80 dark:bg-sky-900/20 text-sky-700 dark:text-sky-300",
                    ura_anime: "bg-rose-100/80 dark:bg-rose-900/20 text-rose-700 dark:text-rose-300",
                    album: "bg-teal-100/80 dark:bg-teal-900/20 text-teal-700 dark:text-teal-300",
                    threed: "bg-gray-100/80 dark:bg-gray-900/20 text-gray-700 dark:text-gray-300",
                    clip: "bg-pink-100/80 dark:bg-pink-900/20 text-pink-700 dark:text-pink-300",
                    drama: "bg-amber-100/80 dark:bg-amber-900/20 text-amber-700 dark:text-amber-300",
                  }[item.itemType] || "bg-violet-100/80 dark:bg-violet-900/20 text-violet-700 dark:text-violet-300";

                  return (
                    <span
                      key={index}
                      className={`px-2 py-0.5 text-xs rounded-full ${tagColorClass}`}
                    >
                      {tag}
                    </span>
                  );
                })}
              </div>
            )}
          </div>
        </div>

        {/* 分隔线 */}
        <div className="h-px bg-gray-200 dark:bg-gray-700 mx-6" />

        {/* 简介 */}
        <div className="p-6 pt-4 pb-4">
          <h4 className="text-sm font-medium text-gray-700 dark:text-gray-300 mb-2">
            {t("description")}
          </h4>
          <p className="text-sm text-gray-600 dark:text-gray-400 leading-relaxed line-clamp-4">
            {item.description || t("noDescription")}
          </p>
        </div>

        {/* 分隔线 */}
        {item.totalEpisodes > 1 && (
          <div className="h-px bg-gray-200 dark:bg-gray-700 mx-6" />
        )}

        {/* 集数列表/选择器 */}
        {item.totalEpisodes > 1 && (
          <div className="p-6 pt-4 pb-4">
            {item.episodes && item.episodes.length > 0 ? (
              <EpisodeList
                episodes={item.episodes}
                selectedEpisode={selectedEpisode}
                onSelect={setSelectedEpisode}
                onPlay={handlePlayEpisode}
                isAlbum={item.itemType === "album"}
              />
            ) : (
              <EpisodeSelector
                totalEpisodes={item.totalEpisodes}
                selectedEpisode={selectedEpisode}
                onSelect={setSelectedEpisode}
                isAlbum={item.itemType === "album"}
              />
            )}
          </div>
        )}

        {/* 分隔线 */}
        <div className="h-px bg-gray-200 dark:bg-gray-700 mx-6" />

        {/* 操作按钮 */}
        <div className="flex items-center gap-4 p-6 pt-4">
          {/* 收藏按钮 */}
          <button
            onClick={handleFavoriteClick}
            disabled={isFavoriteLoading}
            className={`
              flex-1 flex items-center justify-center gap-2 py-3 rounded-xl
              font-medium transition-all duration-200
              ${
                currentFavorited
                  ? "bg-red-100 dark:bg-red-900/30 text-red-600 dark:text-red-400"
                  : "bg-gray-100 dark:bg-gray-700 text-gray-700 dark:text-gray-300 hover:bg-gray-200 dark:hover:bg-gray-600"
              }
              ${isFavoriteLoading ? "opacity-50 cursor-not-allowed" : ""}
            `}
          >
            <Heart
              className={`w-5 h-5 ${currentFavorited ? "fill-current" : ""} ${isFavoriteLoading ? "animate-pulse" : ""}`}
            />
            {currentFavorited ? t("favorited") : t("favorite")}
          </button>

          {/* 播放按钮 */}
          <button
            onClick={handlePlayClick}
            className="flex-1 flex items-center justify-center gap-2 py-3 rounded-xl
                       font-medium text-white
                       bg-gradient-to-r from-violet-400/90 to-fuchsia-400/90
                       hover:from-violet-500 hover:to-fuchsia-500
                       shadow-lg shadow-violet-400/25
                       transition-all duration-200"
          >
            <Play className="w-5 h-5 fill-current" />
            {t("play")}
          </button>
        </div>
      </div>

      {/* 登录弹窗 */}
      <LoginModal
        isOpen={showLoginModal}
        onClose={handleCloseAuthModals}
        onSwitchToRegister={handleSwitchToRegister}
      />

      {/* 注册弹窗 */}
      <RegisterModal
        isOpen={showRegisterModal}
        onClose={handleCloseAuthModals}
        onSwitchToLogin={handleSwitchToLogin}
      />
    </>
  );
}

export default MediaDetailModal;
