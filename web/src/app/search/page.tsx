"use client";

import { useState, useEffect, useCallback, Suspense } from "react";
import { useSearchParams, useRouter } from "next/navigation";
import { Search, Film, Video, PlayCircle, AlertCircle, Tv, Box, Clapperboard } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { useHasRole } from "@/store/authStore";
import { searchAll, type UnifiedSearchResponse } from "@/api/search";
import { SearchBox } from "@/components/search";
import { MediaCard, LoadingSpinner } from "@/components/ui";
import type { BaseMediaInfo } from "@/types/media";
import type { UraAnime } from "@/api/ura-anime";
import type { Anime } from "@/api/anime";
import type { Av } from "@/api/av";
import type { Drama } from "@/api/drama";
import type { Threed } from "@/api/threed";
import type { Clip } from "@/api/clip";
import { buildCoverUrl } from "@/utils/media-url";
import { mediaResources } from "@/config/mediaResources";
import { useMediaDetailPlayback } from "@/hooks/useMediaDetailPlayback";
import { MediaDetailModal } from "@/components/media";
import { HeroBanner } from "@/components/media/HeroBanner";

// 媒体类型选项
const mediaTypeOptions = [
  { key: "all", icon: Search },
  { key: "anime", icon: Film },
  { key: "drama", icon: Tv },
  { key: "av", icon: Video },
  { key: "uraAnime", icon: PlayCircle },
  { key: "threed", icon: Box },
  { key: "clip", icon: Clapperboard },
] as const;

type MediaTypeKey = (typeof mediaTypeOptions)[number]["key"];

// 将各类媒体转换为 BaseMediaInfo 格式
function animeToBaseMedia(anime: Anime): BaseMediaInfo {
  return {
    id: anime.id,
    cnName: anime.titleCn || anime.titleJp || "",
    jpName: anime.titleJp || anime.titleCn || "",
    imageURL: buildCoverUrl(anime.coverUrl, "anime"),
    viewCount: anime.viewCount || 0,
    favoriteCount: anime.favoriteCount || 0,
  };
}

function avToBaseMedia(av: Av): BaseMediaInfo {
  return {
    id: av.id,
    cnName: av.title || av.code || "",
    jpName: av.code || av.title || "",
    imageURL: buildCoverUrl(av.coverUrl, "av"),
    viewCount: av.viewCount || 0,
    favoriteCount: av.favoriteCount || 0,
  };
}

function dramaToBaseMedia(d: Drama): BaseMediaInfo {
  return {
    id: d.id,
    cnName: d.titleCn || "",
    jpName: d.titleOriginal || d.titleCn || "",
    imageURL: buildCoverUrl(d.coverUrl, "drama"),
    viewCount: d.viewCount || 0,
    favoriteCount: d.favoriteCount || 0,
  };
}

function threedToBaseMedia(t: Threed): BaseMediaInfo {
  return {
    id: t.id,
    cnName: t.title,
    jpName: t.title,
    imageURL: buildCoverUrl(t.coverUrl, "threed"),
    viewCount: t.viewCount || 0,
    favoriteCount: t.favoriteCount || 0,
  };
}

function clipToBaseMedia(c: Clip): BaseMediaInfo {
  return {
    id: c.id,
    cnName: c.title,
    jpName: c.actors || c.title,
    imageURL: buildCoverUrl(c.coverUrl, "clip"),
    viewCount: c.viewCount || 0,
    favoriteCount: c.favoriteCount || 0,
  };
}

function uraAnimeToBaseMedia(ura: UraAnime): BaseMediaInfo {
  return {
    id: ura.id,
    cnName: ura.titleJp || "", // 生成类型仅 titleJp
    jpName: ura.titleJp || "",
    imageURL: buildCoverUrl(ura.coverUrl, "ura_anime"),
    viewCount: ura.viewCount || 0,
    favoriteCount: ura.favoriteCount || 0,
  };
}

function SearchContent() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const locale = useLocale();
  const t = useTranslations("search");
  const tNav = useTranslations("nav");
  const tCommon = useTranslations("common");

  const hasAdultAccess = useHasRole(2);

  const keyword = searchParams.get("q") || "";
  const [activeType, setActiveType] = useState<MediaTypeKey>("all");
  const [searchResults, setSearchResults] = useState<UnifiedSearchResponse | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // 执行搜索
  const performSearch = useCallback(
    async (query: string) => {
      if (!query.trim()) {
        setSearchResults(null);
        return;
      }

      setIsLoading(true);
      setError(null);

      try {
        const results = await searchAll(
          query,
          hasAdultAccess,
          1,
          20
        );
        setSearchResults(results);
      } catch (err) {
        console.error("Search failed:", err);
        setError(tCommon("error"));
      } finally {
        setIsLoading(false);
      }
    },
    [hasAdultAccess, tCommon]
  );

  // URL 变化时搜索
  useEffect(() => {
    if (keyword) {
      performSearch(keyword);
    }
  }, [keyword, performSearch]);

  // 处理新搜索
  const handleSearch = useCallback(
    (newKeyword: string) => {
      router.push(`/search?q=${encodeURIComponent(newKeyword)}`);
    },
    [router]
  );

  // 处理类型切换
  const handleTypeChange = useCallback((type: MediaTypeKey) => {
    setActiveType(type);
  }, []);

  // 获取类型标签
  const getTypeLabel = (type: MediaTypeKey): string => {
    if (type === "all") return t("all");
    const labels: Record<string, string> = {
      anime: tNav("anime"),
      drama: tNav("drama"),
      av: tNav("video"),
      uraAnime: tNav("uraAnime"),
      threed: tNav("threed"),
      clip: tNav("clip"),
    };
    return labels[type] || type;
  };

  // 获取当前显示的结果
  const getCurrentResults = useCallback((): {
    items: BaseMediaInfo[];
    type: string;
  }[] => {
    if (!searchResults) return [];

    const results: { items: BaseMediaInfo[]; type: string }[] = [];

    if (activeType === "all" || activeType === "anime") {
      if (searchResults.results.anime.length > 0) {
        results.push({
          type: "anime",
          items: searchResults.results.anime.map(animeToBaseMedia),
        });
      }
    }

    if (activeType === "all" || activeType === "drama") {
      if (searchResults.results.drama.length > 0) {
        results.push({
          type: "drama",
          items: searchResults.results.drama.map(dramaToBaseMedia),
        });
      }
    }

    if (hasAdultAccess && (activeType === "all" || activeType === "av")) {
      if (searchResults.results.av.length > 0) {
        results.push({
          type: "av",
          items: searchResults.results.av.map(avToBaseMedia),
        });
      }
    }

    if (hasAdultAccess && (activeType === "all" || activeType === "uraAnime")) {
      if (searchResults.results.uraAnime.length > 0) {
        results.push({
          type: "uraAnime",
          items: searchResults.results.uraAnime.map(uraAnimeToBaseMedia),
        });
      }
    }

    if (hasAdultAccess && (activeType === "all" || activeType === "threed")) {
      if (searchResults.results.threed.length > 0) {
        results.push({
          type: "threed",
          items: searchResults.results.threed.map(threedToBaseMedia),
        });
      }
    }

    if (hasAdultAccess && (activeType === "all" || activeType === "clip")) {
      if (searchResults.results.clip.length > 0) {
        results.push({
          type: "clip",
          items: searchResults.results.clip.map(clipToBaseMedia),
        });
      }
    }

    return results;
  }, [searchResults, activeType, hasAdultAccess]);

  // 点击卡片 → 详情弹窗 (与列表页/首页同语义, 播放自动续播)
  const detail = useMediaDetailPlayback();
  const handleCardClick = useCallback(
    (type: string, id: number) => {
      const configKey = (type === "uraAnime" ? "uraAnime" : type) as keyof typeof mediaResources;
      const config = mediaResources[configKey];
      if (config) void detail.openDetail(config, id);
    },
    [detail]
  );

  const displayResults = getCurrentResults();
  const totalResults = searchResults?.counts.total || 0;

  return (
    <>
      <HeroBanner images={["/banners/search-banner.webp"]} title={locale === "zh" ? "检索" : "検索"} height="compact" />
    <div className="max-w-7xl mx-auto px-4 py-8">
      {/* 搜索头部 */}
      <div className="mb-8">
        <div className="flex items-center gap-3 mb-6">
          <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-purple-500 to-red-500 flex items-center justify-center">
            <Search className="w-6 h-6 text-white" />
          </div>
          <div>
            <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">
              {t("title")}
            </h1>
            {keyword && (
              <p className="text-sm text-gray-500 dark:text-gray-400">
                {t("resultsFor", { keyword })}
                {searchResults && ` (${totalResults} ${t("resultsCount")})`}
              </p>
            )}
          </div>
        </div>

        {/* 搜索框 */}
        <SearchBox
          defaultValue={keyword}
          onSearch={handleSearch}
          isLoading={isLoading}
          autoFocus={!keyword}
          className="max-w-xl"
        />
      </div>

      {/* 类型筛选 */}
      {searchResults && totalResults > 0 && (
        <div className="flex flex-wrap items-center gap-2 mb-8">
          {mediaTypeOptions.map((option) => {
            // 没有成人权限时隐藏 AV 和 UraAnime
            if (!hasAdultAccess && (option.key === "av" || option.key === "uraAnime")) {
              return null;
            }

            const Icon = option.icon;
            const count =
              option.key === "all"
                ? totalResults
                : searchResults.counts[option.key as keyof typeof searchResults.counts] || 0;

            // 隐藏无结果的类型 (除了 all)
            if (option.key !== "all" && count === 0) return null;

            return (
              <button
                key={option.key}
                onClick={() => handleTypeChange(option.key)}
                className={`flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-medium transition-colors ${
                  activeType === option.key
                    ? "bg-gradient-to-r from-purple-500 to-red-500 text-white"
                    : "bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-700"
                }`}
              >
                <Icon className="w-4 h-4" />
                {getTypeLabel(option.key)}
                <span className="ml-1 opacity-70">({count})</span>
              </button>
            );
          })}
        </div>
      )}

      {/* 搜索结果 */}
      {isLoading ? (
        <div className="flex justify-center py-16">
          <LoadingSpinner size="lg" />
        </div>
      ) : error ? (
        <div className="text-center py-16">
          <AlertCircle className="w-16 h-16 mx-auto text-red-400 mb-4" />
          <p className="text-gray-500 dark:text-gray-400">{error}</p>
          <button
            onClick={() => performSearch(keyword)}
            className="mt-4 px-4 py-2 rounded-lg text-sm font-medium text-white bg-gradient-to-r from-purple-500 to-red-500 hover:from-purple-600 hover:to-red-600"
          >
            {tCommon("retry")}
          </button>
        </div>
      ) : !keyword ? (
        <div className="text-center py-16">
          <Search className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
          <p className="text-gray-500 dark:text-gray-400">{t("enterKeyword")}</p>
        </div>
      ) : totalResults === 0 ? (
        <div className="text-center py-16">
          <Search className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
          <p className="text-gray-500 dark:text-gray-400">{t("noResults")}</p>
        </div>
      ) : (
        <div className="space-y-8">
          {displayResults.map(({ type, items }) => (
            <div key={type}>
              {/* 分类标题 (仅在 all 模式下显示) */}
              {activeType === "all" && (
                <h2 className="text-lg font-semibold text-gray-800 dark:text-gray-200 mb-4 flex items-center gap-2">
                  {type === "anime" && <Film className="w-5 h-5" />}
                  {type === "av" && <Video className="w-5 h-5" />}
                  {type === "uraAnime" && <PlayCircle className="w-5 h-5" />}
                  {getTypeLabel(type as MediaTypeKey)}
                </h2>
              )}

              {/* 卡片网格 */}
              <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 gap-4">
                {items.map((item) => (
                  <MediaCard
                    key={`${type}-${item.id}`}
                    item={item}
                    onClick={() => handleCardClick(type, item.id)}
                  />
                ))}
              </div>
            </div>
          ))}
        </div>
      )}

      <MediaDetailModal
        item={detail.selectedItem}
        isOpen={detail.isDetailOpen}
        onClose={detail.closeDetail}
        onPlay={detail.handlePlay}
      />
    </div>
    </>
  );
}

export default function SearchPage() {
  return (
    <Suspense
      fallback={
        <div className="min-h-screen flex items-center justify-center">
          <LoadingSpinner size="lg" />
        </div>
      }
    >
      <SearchContent />
    </Suspense>
  );
}
