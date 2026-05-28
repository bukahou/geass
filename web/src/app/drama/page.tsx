"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { Tv, TrendingUp, Heart, Clock, Search, X, Globe } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { MediaCard, MediaGrid, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media";
import {
  listDrama,
  searchDrama,
  rankDrama,
  getDramaById,
  incrementDramaView,
  RankDramaBy,
  type Drama,
} from "@/api/drama";
import { dramaDetailToMediaItem, type MediaItemBase } from "@/utils/mediaAdapter";
import { buildCoverUrl } from "@/utils/media-url";
import { usePlayerStore } from "@/store/playerStore";
import type { BaseMediaInfo } from "@/types/media";

type SortType = "release" | "popular" | "favorite";

const sortOptions: { key: SortType; icon: typeof Clock }[] = [
  { key: "release", icon: Clock },
  { key: "popular", icon: TrendingUp },
  { key: "favorite", icon: Heart },
];

// Country options
const COUNTRIES = [
  { value: "CN", labelZh: "国产剧", labelJa: "中国ドラマ" },
  { value: "JP", labelZh: "日剧", labelJa: "日本ドラマ" },
  { value: "KR", labelZh: "韩剧", labelJa: "韓国ドラマ" },
  { value: "US", labelZh: "美剧", labelJa: "アメリカドラマ" },
  { value: "UK", labelZh: "英剧", labelJa: "イギリスドラマ" },
  { value: "HK", labelZh: "港剧", labelJa: "香港ドラマ" },
  { value: "TW", labelZh: "台剧", labelJa: "台湾ドラマ" },
];

// Convert Drama to BaseMediaInfo for MediaCard
function dramaToBaseMedia(drama: Drama): BaseMediaInfo {
  return {
    id: drama.id,
    cnName: drama.titleCn || drama.titleOriginal || "",
    jpName: drama.titleOriginal || drama.titleCn || "",
    imageURL: buildCoverUrl(drama.coverUrl, "drama"),
    viewCount: drama.viewCount || 0,
    favoriteCount: drama.favoriteCount || 0,
  };
}

export default function DramaPage() {
  const router = useRouter();
  const locale = useLocale();
  const tCommon = useTranslations("common");
  const tFilter = useTranslations("filter");

  // Filter states
  const [sortBy, setSortBy] = useState<SortType>("release");
  const [searchKeyword, setSearchKeyword] = useState("");
  const [selectedCountry, setSelectedCountry] = useState<string>("");

  // Data states
  const [isLoading, setIsLoading] = useState(false);
  const [dramaList, setDramaList] = useState<Drama[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);

  // Detail modal state
  const [selectedItem, setSelectedItem] = useState<MediaItemBase | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

  // Infinite scroll ref
  const loadMoreRef = useRef<HTMLDivElement>(null);

  // Search input ref for debounce
  const searchTimeoutRef = useRef<NodeJS.Timeout | null>(null);

  // 当前详情的剧集 URL 表 (集号→完整 URL), 播放时写入 playerStore 供 player 切集用
  const episodeUrlsRef = useRef<Map<number, string>>(new Map());

  // Load data with filters
  const loadData = useCallback(
    async (pageNum: number, append = false) => {
      if (isLoading) return;
      setIsLoading(true);

      try {
        const pageSize = 24;
        // 新 BFF 直接返回裸 body (DramaPage)。优先级: 搜索 > 国家过滤 > 排序
        // sortBy: popular→view; drama 无 rating
        let pageData;
        if (searchKeyword.trim()) {
          pageData = await searchDrama({ keyword: searchKeyword.trim(), page: pageNum, pageSize });
        } else if (selectedCountry) {
          pageData = await listDrama({ country: selectedCountry, page: pageNum, pageSize });
        } else {
          const by: RankDramaBy = sortBy === "popular" ? RankDramaBy.view : (sortBy as RankDramaBy);
          pageData = await rankDrama({ by, page: pageNum, pageSize });
        }

        const list = pageData?.list ?? [];
        if (append) {
          setDramaList((prev) => [...prev, ...list]);
        } else {
          setDramaList(list);
        }
        setHasMore(list.length === pageSize);
      } catch (error) {
        console.error("Load drama list failed:", error);
      } finally {
        setIsLoading(false);
      }
    },
    [sortBy, searchKeyword, selectedCountry, isLoading]
  );

  // Reset and reload when filters change
  useEffect(() => {
    setPage(1);
    setDramaList([]);
    loadData(1, false);
  }, [sortBy, selectedCountry, searchKeyword]);

  // Load more (called by intersection observer)
  const handleLoadMore = useCallback(() => {
    if (isLoading || !hasMore) return;
    const nextPage = page + 1;
    setPage(nextPage);
    loadData(nextPage, true);
  }, [page, loadData, isLoading, hasMore]);

  // Infinite scroll with Intersection Observer
  useEffect(() => {
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading && dramaList.length > 0) {
          handleLoadMore();
        }
      },
      { threshold: 0.1 }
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
  }, [handleLoadMore, hasMore, isLoading, dramaList.length]);

  // Sort change
  const handleSortChange = useCallback((sort: SortType) => {
    setSortBy(sort);
  }, []);

  // Search with debounce
  const handleSearchChange = useCallback((value: string) => {
    if (searchTimeoutRef.current) {
      clearTimeout(searchTimeoutRef.current);
    }
    searchTimeoutRef.current = setTimeout(() => {
      setSearchKeyword(value);
    }, 500);
  }, []);

  // Clear search
  const handleClearSearch = useCallback(() => {
    setSearchKeyword("");
    const input = document.getElementById("drama-search-input") as HTMLInputElement;
    if (input) input.value = "";
  }, []);

  // Country selection
  const handleCountryClick = useCallback((country: string) => {
    setSelectedCountry((prev) => (prev === country ? "" : country));
  }, []);

  // Clear country
  const handleClearCountry = useCallback(() => {
    setSelectedCountry("");
  }, []);

  // Open detail modal - 新 BFF 一次带回 episodes + tagIds
  const handleCardClick = useCallback(async (drama: Drama) => {
    try {
      const detail = await getDramaById(drama.id);
      // 剧集 num→url 暂存, 播放时写入 playerStore (player 切集用)
      episodeUrlsRef.current = new Map(
        detail.episodes.map((e) => [e.episodeNum, e.url])
      );
      setSelectedItem(dramaDetailToMediaItem(detail));
      setIsDetailOpen(true);
    } catch (error) {
      console.error("Failed to fetch drama details:", error);
    }
  }, []);

  // Close detail modal
  const handleCloseDetail = useCallback(() => {
    setIsDetailOpen(false);
    setSelectedItem(null);
  }, []);

  // Handle play — 新模型: 每集完整 URL 走 playerStore, query 带当前集 url
  const handlePlay = useCallback(
    (item: MediaItemBase, episode: number) => {
      const urls = episodeUrlsRef.current;
      usePlayerStore.getState().setEpisodeUrls(urls);
      incrementDramaView(item.id).catch(() => {}); // 观看 +1, fire-and-forget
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

  const sortLabels: Record<SortType, string> = {
    release: tFilter("latest"),
    popular: tFilter("mostViewed"),
    favorite: tFilter("mostFavorited"),
  };

  // Get country label based on locale
  const getCountryLabel = (country: typeof COUNTRIES[0]) => {
    return locale === "zh" ? country.labelZh : country.labelJa;
  };

  return (
    <div className="max-w-7xl mx-auto px-4 py-8">
      {/* Page Header */}
      <div className="flex items-center gap-3 mb-6">
        <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-amber-400/90 to-orange-400/90 flex items-center justify-center">
          <Tv className="w-6 h-6 text-white" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">
            {locale === "zh" ? "电视剧" : "ドラマ"}
          </h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {locale === "zh" ? "精彩剧集" : "ドラマシリーズ"}
          </p>
        </div>
      </div>

      {/* Main Content with Sidebar */}
      <div className="flex gap-6">
        {/* Left: Content Area */}
        <div className="flex-1 min-w-0">
          {/* Filter Bar */}
          <div className="flex flex-wrap items-center gap-4 mb-6">
            <span className="text-sm text-gray-500 dark:text-gray-400">
              {tFilter("sortBy")}:
            </span>
            <div className="flex gap-2">
              {sortOptions.map((option) => {
                const Icon = option.icon;
                const isDisabled = !!searchKeyword || !!selectedCountry;
                const isActive = sortBy === option.key && !isDisabled;
                return (
                  <button
                    key={option.key}
                    onClick={() => handleSortChange(option.key)}
                    disabled={isDisabled}
                    className={`flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-medium
                               transition-all duration-200
                               ${
                                 isActive
                                   ? "bg-amber-100/80 dark:bg-amber-900/20 text-amber-700 dark:text-amber-300"
                                   : "bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-700"
                               }
                               ${isDisabled ? "opacity-50 cursor-not-allowed" : ""}`}
                  >
                    <Icon className="w-4 h-4" />
                    {sortLabels[option.key]}
                  </button>
                );
              })}
            </div>
          </div>

          {/* Content */}
          {isLoading && dramaList.length === 0 ? (
            <div className="flex justify-center py-16">
              <LoadingSpinner size="lg" />
            </div>
          ) : dramaList.length === 0 ? (
            <div className="text-center py-16">
              <Tv className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
              <p className="text-gray-500 dark:text-gray-400">{tCommon("noData")}</p>
            </div>
          ) : (
            <>
              <MediaGrid>
                {dramaList.map((drama) => (
                  <MediaCard
                    key={drama.id}
                    item={dramaToBaseMedia(drama)}
                    onClick={() => handleCardClick(drama)}
                  />
                ))}
              </MediaGrid>

              {/* Infinite Scroll Sentinel */}
              <div ref={loadMoreRef} className="flex justify-center py-8">
                {isLoading && <LoadingSpinner size="md" />}
                {!hasMore && dramaList.length > 0 && (
                  <p className="text-gray-400 dark:text-gray-500 text-sm">
                    {tCommon("noMoreData")}
                  </p>
                )}
              </div>
            </>
          )}
        </div>

        {/* Right: Filters Sidebar */}
        <div className="w-64 flex-shrink-0 hidden lg:block">
          <div className="sticky top-24 space-y-4">
            {/* Search Box */}
            <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
              <div className="flex items-center gap-2 mb-3">
                <Search className="w-4 h-4 text-gray-500" />
                <h3 className="font-medium text-gray-800 dark:text-gray-200">
                  {tCommon("search")}
                </h3>
              </div>
              <div className="relative">
                <input
                  id="drama-search-input"
                  type="text"
                  placeholder={tCommon("searchPlaceholder")}
                  onChange={(e) => handleSearchChange(e.target.value)}
                  className="w-full pl-3 pr-8 py-2 rounded-lg border border-gray-200 dark:border-gray-600
                           bg-gray-50 dark:bg-gray-700 text-gray-800 dark:text-gray-200 text-sm
                           focus:outline-none focus:ring-2 focus:ring-amber-400 dark:focus:ring-amber-400
                           placeholder-gray-400 dark:placeholder-gray-500"
                />
                {searchKeyword && (
                  <button
                    onClick={handleClearSearch}
                    className="absolute right-2 top-1/2 -translate-y-1/2 p-0.5 rounded-full hover:bg-gray-200 dark:hover:bg-gray-600"
                  >
                    <X className="w-3.5 h-3.5 text-gray-400" />
                  </button>
                )}
              </div>
            </div>

            {/* Country Filter */}
            <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
              <div className="flex items-center justify-between mb-4">
                <h3 className="font-medium text-gray-800 dark:text-gray-200 flex items-center gap-2">
                  <Globe className="w-4 h-4" />
                  {locale === "zh" ? "地区" : "地域"}
                </h3>
                {selectedCountry && (
                  <button
                    onClick={handleClearCountry}
                    className="text-xs text-amber-600 dark:text-amber-400 hover:underline"
                  >
                    {tFilter("clearAll")}
                  </button>
                )}
              </div>

              <div className="flex flex-wrap gap-2">
                {COUNTRIES.map((country) => {
                  const isSelected = selectedCountry === country.value;
                  return (
                    <button
                      key={country.value}
                      onClick={() => handleCountryClick(country.value)}
                      className={`px-3 py-1.5 rounded-full text-xs font-medium transition-all
                                 ${
                                   isSelected
                                     ? "bg-amber-400/90 text-white"
                                     : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300 hover:bg-amber-100/80 dark:hover:bg-amber-900/20"
                                 }`}
                    >
                      {getCountryLabel(country)}
                    </button>
                  );
                })}
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* Detail Modal */}
      <MediaDetailModal
        item={selectedItem}
        isOpen={isDetailOpen}
        onClose={handleCloseDetail}
        onPlay={handlePlay}
      />
    </div>
  );
}
