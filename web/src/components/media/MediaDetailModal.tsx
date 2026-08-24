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
  Clock,
  Globe,
  Star,
  User,
  Bookmark,
  Layers,
} from "lucide-react";
import { EpisodeSelector } from "./EpisodeSelector";
import { EpisodeList } from "./EpisodeList";
import { StillsGallery } from "./StillsGallery";
import { useAuthStore } from "@/store/authStore";
import { useFavoriteStore } from "@/store/favoriteStore";
import type { MediaType } from "@/api/favorites";
import { LoginModal, RegisterModal } from "@/components/auth";
import type { MediaItemBase } from "@/utils/mediaAdapter";
import { formatReleaseDate } from "@/utils/dateFormat";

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
  const { toggle, isFavorited, displayCount, batchCheck } = useFavoriteStore();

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

  // 打开弹窗时检查收藏状态 (batchCheck 不覆盖用户本地已操作的乐观态)
  useEffect(() => {
    if (isOpen && item && isAuthenticated) {
      void batchCheck(item.itemType as MediaType, [item.id]);
    }
  }, [isOpen, item, isAuthenticated, batchCheck]);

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
      // 没有 onPlay 时不再自行拼 URL。此前这里走 buildEpisodeUrl(item.folderURL, ...),
      // 但 folderURL 早已恒为空 —— proto 把 media_folder 设为 reserved 后 API 就不返回它了,
      // 那条兜底只会打开一个 404 地址。播放 URL 的唯一来源是后端 (CLAUDE.md #11)。
      console.error("[MediaDetailModal] 缺少 onPlay 处理器, 无法播放", {
        itemType: item.itemType,
        id: item.id,
        episode: episodeNum,
      });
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

  // 后端已拼好完整 CDN URL (CLAUDE.md #11), 前端只在缺图时兜一张占位
  const imageUrl = item.imageURL || "/placeholder.png";
  const zh = locale === "zh";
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

        {/* 顶部大图: 电影 = 16:9 剧照 (限高); av = 3:2 横版封套本身 (不限高, 封套上的文字带裁了就看不清)。
            无 backdropURL 的资源整块不渲染。渐变压暗保证下方标题可读, 视觉上与卡片区无缝衔接。 */}
        {item.backdropURL && (
          <div className={`relative w-full overflow-hidden rounded-t-2xl ${
            item.coverLayout === "wide" ? "aspect-[3/2]" : "aspect-video max-h-52"
          }`}>
            <Image
              src={item.backdropURL}
              alt=""
              fill
              className="object-cover"
              sizes="(max-width: 640px) 100vw, 576px"
            />
            <div className="absolute inset-0 bg-gradient-to-t from-white dark:from-gray-800 via-transparent to-transparent" />
          </div>
        )}

        {/* 头部区域 */}
        <div className={`flex flex-col sm:flex-row gap-4 p-6 pb-4 ${item.backdropURL ? "-mt-10 relative" : ""}`}>
          {/* 封面图 (wide 形态的封面已作为顶部 hero 铺满, 不再重复渲染; 横图塞进 3:4 竖框会压成细条) */}
          {item.coverLayout !== "wide" && (
            <div className="relative w-full sm:w-40 aspect-[3/4] sm:aspect-auto sm:h-56 flex-shrink-0 rounded-xl overflow-hidden shadow-lg">
              <Image
                src={imageUrl}
                alt={displayTitle}
                fill
                className="object-cover"
                sizes="(max-width: 640px) 100vw, 160px"
              />
            </div>
          )}

          {/* 元信息 */}
          <div className="flex-1 min-w-0">
            {/* 标题 */}
            <h2 className="text-xl sm:text-2xl font-bold text-gray-900 dark:text-gray-100 mb-1 line-clamp-2">
              {displayTitle}
            </h2>

            {/* 番号 (av): 标题正下方独立一行, 对齐 iOS AvDetailView */}
            {item.code && (
              <p className="font-mono text-sm tracking-wide text-gray-500 dark:text-gray-400 mb-1">
                {item.code}
              </p>
            )}

            {/* 季号 (drama): 同一部剧的不同季是独立条目, 标题上未必看得出来 */}
            {item.seasonNumber != null && item.seasonNumber > 0 && (
              <p className="text-sm text-gray-500 dark:text-gray-400 mb-1">
                {t("season", { num: item.seasonNumber })}
              </p>
            )}

            {/* 英文标题 (av, r18.dev) */}
            {item.titleEn && (
              <p className="text-xs text-gray-400 dark:text-gray-500 mb-2 line-clamp-2">
                {item.titleEn}
              </p>
            )}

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
                  {formatReleaseDate(item.releaseDate)}
                </span>
              )}
              {item.category && (
                <span className="flex items-center gap-1">
                  <Tag className="w-4 h-4" />
                  {item.category}
                </span>
              )}
              {/* レーベル (av): 与 category(maker) 是两个维度, 相同时不重复显示 */}
              {item.label && item.label !== item.category && (
                <span className="flex items-center gap-1">
                  <Bookmark className="w-4 h-4" />
                  {item.label}
                </span>
              )}
              {/* 以下三项: 电影 / av 按各自有的填充 */}
              {item.runtime != null && item.runtime > 0 && (
                <span className="flex items-center gap-1">
                  <Clock className="w-4 h-4" />
                  {item.runtime} {zh ? "分钟" : "分"}
                </span>
              )}
              {/* 单集时长 (drama): 语义是"每集约 N 分", 与 runtime 的"全片 N 分钟"不同 */}
              {item.episodeRuntime != null && item.episodeRuntime > 0 && (
                <span className="flex items-center gap-1">
                  <Clock className="w-4 h-4" />
                  {t("episodeRuntime", { num: item.episodeRuntime })}
                </span>
              )}
              {item.country && (
                <span className="flex items-center gap-1">
                  <Globe className="w-4 h-4" />
                  {item.country.split(",").join(" / ")}
                </span>
              )}
              {item.rating != null && item.rating > 0 && (
                <span className="flex items-center gap-1 text-amber-500 font-semibold tabular-nums">
                  <Star className="w-4 h-4 fill-current" />
                  {item.rating.toFixed(1)}
                </span>
              )}
            </div>

            {/* 人物 / 系列 (电影 / av 按各自有的填充, 缺省不渲染) */}
            {(item.actors || item.director || item.series) && (
              <div className="space-y-1 text-sm text-gray-600 dark:text-gray-400 mb-3">
                {item.actors && (
                  <div className="flex items-start gap-1.5">
                    <User className="w-4 h-4 mt-0.5 flex-shrink-0" />
                    <span className="line-clamp-1">
                      {t("actors")}: {item.actors.split(",").join(" / ")}
                    </span>
                  </div>
                )}
                {item.director && (
                  <div className="flex items-start gap-1.5">
                    <User className="w-4 h-4 mt-0.5 flex-shrink-0" />
                    <span className="line-clamp-1">
                      {t("director")}: {item.director.split(",").join(" / ")}
                    </span>
                  </div>
                )}
                {item.series && (
                  <div className="flex items-start gap-1.5">
                    <Layers className="w-4 h-4 mt-0.5 flex-shrink-0" />
                    <span className="line-clamp-1">
                      {t("series")}: {item.series}
                    </span>
                  </div>
                )}
              </div>
            )}

            {/* 统计数据 */}
            <div className="flex items-center gap-4 text-sm">
              <span className="flex items-center gap-1.5 text-gray-600 dark:text-gray-400">
                <Eye className="w-4 h-4" />
                {t("views", { count: formatNumber(item.viewCount) })}
              </span>
              <span className="flex items-center gap-1.5 text-gray-600 dark:text-gray-400">
                <Heart className="w-4 h-4" />
                {/* 收藏数 = 服务端基准 + 我的操作增量 (乐观实时变化) */}
                {t("favorites", {
                  count: formatNumber(
                    displayCount(item.itemType as MediaType, item.id, item.favoriteCount)
                  ),
                })}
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
                    movie: "bg-indigo-100/80 dark:bg-indigo-900/20 text-indigo-700 dark:text-indigo-300",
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

        {/* 剧照 (av; 后端按张数拼好的完整 URL, 无剧照即不渲染) */}
        {item.stillURLs && item.stillURLs.length > 0 && (
          <>
            <div className="h-px bg-gray-200 dark:bg-gray-700 mx-6" />
            <div className="p-6 pt-4 pb-4">
              <h4 className="text-sm font-medium text-gray-700 dark:text-gray-300 mb-2">
                {t("stills")}
                <span className="ml-1.5 text-gray-400 dark:text-gray-500 tabular-nums">{item.stillURLs.length}</span>
              </h4>
              <StillsGallery urls={item.stillURLs} title={item.title} />
            </div>
          </>
        )}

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
            className={`
              flex-1 flex items-center justify-center gap-2 py-3 rounded-xl
              font-medium transition-all duration-200 active:scale-95
              ${
                currentFavorited
                  ? "bg-red-100 dark:bg-red-900/30 text-red-600 dark:text-red-400"
                  : "bg-gray-100 dark:bg-gray-700 text-gray-700 dark:text-gray-300 hover:bg-gray-200 dark:hover:bg-gray-600"
              }
            `}
          >
            <Heart
              className={`w-5 h-5 transition-transform duration-200 ${currentFavorited ? "fill-current scale-110" : ""}`}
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
