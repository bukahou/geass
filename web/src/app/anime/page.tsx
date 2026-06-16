"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { Film, TrendingUp, Heart, Clock, Search, X, Calendar } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { MediaCard, MediaGrid, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media";
import {
  listAnime,
  searchAnime,
  rankAnime,
  getAnimeById,
  incrementAnimeView,
  RankAnimeBy,
  type Anime,
} from "@/api/anime";
import { getAnimeUsedTags } from "@/api/tag";
import { animeDetailToMediaItem, type MediaItemBase } from "@/utils/mediaAdapter";
import { buildCoverUrl } from "@/utils/media-url";
import { usePlayerStore } from "@/store/playerStore";
import type { Tag, BaseMediaInfo } from "@/types/media";

type SortType = "release" | "view" | "favorite";

const sortOptions: { key: SortType; icon: typeof Clock }[] = [
  { key: "release", icon: Clock },
  { key: "view", icon: TrendingUp },
  { key: "favorite", icon: Heart },
];

// Season quarters
const SEASONS = ["冬", "春", "夏", "秋"] as const;
const SEASON_LABELS: Record<string, Record<string, string>> = {
  zh: { "冬": "冬", "春": "春", "夏": "夏", "秋": "秋" },
  ja: { "冬": "冬", "春": "春", "夏": "夏", "秋": "秋" },
};

// Generate season options (last 3 years)
function generateSeasonOptions(): string[] {
  const currentYear = new Date().getFullYear();
  const currentMonth = new Date().getMonth() + 1;
  const seasons: string[] = [];

  // Determine current season index
  let currentSeasonIdx = 0;
  if (currentMonth >= 1 && currentMonth <= 3) currentSeasonIdx = 0; // 冬
  else if (currentMonth >= 4 && currentMonth <= 6) currentSeasonIdx = 1; // 春
  else if (currentMonth >= 7 && currentMonth <= 9) currentSeasonIdx = 2; // 夏
  else currentSeasonIdx = 3; // 秋

  // Generate seasons from current backwards for 3 years (12 seasons)
  for (let i = 0; i < 12; i++) {
    let seasonIdx = currentSeasonIdx - i;
    let year = currentYear;

    while (seasonIdx < 0) {
      seasonIdx += 4;
      year -= 1;
    }

    seasons.push(`${year}${SEASONS[seasonIdx]}`);
  }

  return seasons;
}

// Convert Anime to BaseMediaInfo for MediaCard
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

export default function AnimePage() {
  const router = useRouter();
  const locale = useLocale();
  const tAnime = useTranslations("anime");
  const tFilter = useTranslations("filter");
  const tCommon = useTranslations("common");

  // Filter states
  const [sortBy, setSortBy] = useState<SortType>("release");
  const [searchKeyword, setSearchKeyword] = useState("");
  const [selectedTags, setSelectedTags] = useState<number[]>([]);
  const [selectedSeason, setSelectedSeason] = useState<string>("");
  const [tags, setTags] = useState<Tag[]>([]);
  const [seasonOptions] = useState<string[]>(() => generateSeasonOptions());

  // Data states
  const [isLoading, setIsLoading] = useState(false);
  const [animeList, setAnimeList] = useState<Anime[]>([]);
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

  // Load tags on mount
  useEffect(() => {
    async function fetchTags() {
      try {
        const response = await getAnimeUsedTags() as any;
        // API 返回 { code, message, data: [...] } 结构
        const tagsData = response?.data || response || [];
        setTags(Array.isArray(tagsData) ? tagsData : []);
      } catch (error) {
        console.error("Failed to load tags:", error);
        setTags([]);
      }
    }
    fetchTags();
  }, []);

  // Load data with filters
  const loadData = useCallback(
    async (pageNum: number, append = false) => {
      if (isLoading) return;
      setIsLoading(true);

      try {
        const pageSize = 24;
        // 新 BFF 直接返回裸 body (AnimePage), 优先级: 搜索 > 过滤(季度+标签) > 排序
        let pageData;
        if (searchKeyword.trim()) {
          pageData = await searchAnime({ keyword: searchKeyword.trim(), page: pageNum, pageSize });
        } else if (selectedSeason || selectedTags.length > 0) {
          // 过滤: season + tag (tag 为逗号分隔的 ID, AND 语义)
          pageData = await listAnime({
            page: pageNum,
            pageSize,
            ...(selectedSeason && { season: selectedSeason }),
            ...(selectedTags.length > 0 && { tag: selectedTags.join(",") }),
          });
        } else {
          // 仅排序: by = release/view/favorite
          pageData = await rankAnime({ by: sortBy as RankAnimeBy, page: pageNum, pageSize });
        }

        const list = pageData?.list ?? [];
        if (append) {
          setAnimeList((prev) => [...prev, ...list]);
        } else {
          setAnimeList(list);
        }
        setHasMore(list.length === pageSize);
      } catch (error) {
        console.error("Load anime list failed:", error);
      } finally {
        setIsLoading(false);
      }
    },
    [sortBy, searchKeyword, selectedTags, selectedSeason, isLoading]
  );

  // Reset and reload when filters change
  useEffect(() => {
    setPage(1);
    setAnimeList([]);
    loadData(1, false);
  }, [sortBy, selectedTags, selectedSeason, searchKeyword]);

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
        if (entries[0].isIntersecting && hasMore && !isLoading && animeList.length > 0) {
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
  }, [handleLoadMore, hasMore, isLoading, animeList.length]);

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
    const input = document.getElementById("anime-search-input") as HTMLInputElement;
    if (input) input.value = "";
  }, []);

  // Toggle tag selection
  const handleTagClick = useCallback((tagId: number) => {
    setSelectedTags((prev) => {
      if (prev.includes(tagId)) {
        return prev.filter((id) => id !== tagId);
      }
      return [...prev, tagId];
    });
  }, []);

  // Clear all tags
  const handleClearTags = useCallback(() => {
    setSelectedTags([]);
  }, []);

  // Season selection
  const handleSeasonClick = useCallback((season: string) => {
    setSelectedSeason((prev) => (prev === season ? "" : season));
  }, []);

  // Clear season
  const handleClearSeason = useCallback(() => {
    setSelectedSeason("");
  }, []);

  // Open detail modal - 新 BFF 一次带回 episodes + tagIds
  const handleCardClick = useCallback(async (anime: Anime) => {
    try {
      const detail = await getAnimeById(anime.id);
      // tagIds → 标签名 (用页面已加载的 tags 字典解析)
      const tagNames = detail.tagIds
        .map((id) => tags.find((t) => t.id === id))
        .map((t) => (t ? (locale === "zh" ? t.nameCn : t.nameJp) : undefined))
        .filter((n): n is string => !!n);
      // 剧集 num→url 暂存, 播放时写入 playerStore (player 切集用)
      episodeUrlsRef.current = new Map(
        detail.episodes.map((e) => [e.episodeNum, e.url])
      );
      setSelectedItem(animeDetailToMediaItem(detail, tagNames));
      setIsDetailOpen(true);
    } catch (error) {
      console.error("Failed to fetch anime details:", error);
    }
  }, [tags, locale]);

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
      // 观看 +1 (用户点开播放时, fire-and-forget)
      incrementAnimeView(item.id).catch(() => {});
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
    view: tFilter("mostViewed"),
    favorite: tFilter("mostFavorited"),
  };

  // Get tag display name based on locale
  const getTagName = (tag: Tag) => {
    if (locale === "zh") return tag.nameCn || tag.nameJp || tag.nameEn || "";
    return tag.nameJp || tag.nameCn || tag.nameEn || "";
  };

  return (
    <div className="max-w-7xl mx-auto px-4 py-8">
      {/* Page Header */}
      <div className="flex items-center gap-3 mb-6">
        <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-violet-400/90 to-fuchsia-400/90 flex items-center justify-center">
          <Film className="w-6 h-6 text-white" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">
            {tAnime("title")}
          </h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {tAnime("subtitle")}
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
                const isDisabled = !!searchKeyword || selectedTags.length > 0 || !!selectedSeason;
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
                                   ? "bg-violet-100/80 dark:bg-violet-900/20 text-violet-700 dark:text-violet-300"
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
          {isLoading && animeList.length === 0 ? (
            <div className="flex justify-center py-16">
              <LoadingSpinner size="lg" />
            </div>
          ) : animeList.length === 0 ? (
            <div className="text-center py-16">
              <Film className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
              <p className="text-gray-500 dark:text-gray-400">{tCommon("noData")}</p>
            </div>
          ) : (
            <>
              <MediaGrid>
                {animeList.map((anime) => (
                  <MediaCard
                    key={anime.id}
                    item={animeToBaseMedia(anime)}
                    onClick={() => handleCardClick(anime)}
                  />
                ))}
              </MediaGrid>

              {/* Infinite Scroll Sentinel */}
              <div ref={loadMoreRef} className="flex justify-center py-8">
                {isLoading && <LoadingSpinner size="md" />}
                {!hasMore && animeList.length > 0 && (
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
                  id="anime-search-input"
                  type="text"
                  placeholder={tCommon("searchPlaceholder")}
                  onChange={(e) => handleSearchChange(e.target.value)}
                  className="w-full pl-3 pr-8 py-2 rounded-lg border border-gray-200 dark:border-gray-600
                           bg-gray-50 dark:bg-gray-700 text-gray-800 dark:text-gray-200 text-sm
                           focus:outline-none focus:ring-2 focus:ring-violet-400 dark:focus:ring-violet-400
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

            {/* Season Filter */}
            <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
              <div className="flex items-center justify-between mb-4">
                <h3 className="font-medium text-gray-800 dark:text-gray-200 flex items-center gap-2">
                  <Calendar className="w-4 h-4" />
                  {tFilter("season")}
                </h3>
                {selectedSeason && (
                  <button
                    onClick={handleClearSeason}
                    className="text-xs text-violet-600 dark:text-violet-400 hover:underline"
                  >
                    {tFilter("clearAll")}
                  </button>
                )}
              </div>

              <div className="flex flex-wrap gap-2 max-h-[30vh] overflow-y-auto">
                {seasonOptions.map((season) => {
                  const isSelected = selectedSeason === season;
                  return (
                    <button
                      key={season}
                      onClick={() => handleSeasonClick(season)}
                      className={`px-3 py-1.5 rounded-full text-xs font-medium transition-all
                                 ${
                                   isSelected
                                     ? "bg-violet-400/90 text-white"
                                     : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300 hover:bg-violet-100/80 dark:hover:bg-violet-900/20"
                                 }`}
                    >
                      {season}
                    </button>
                  );
                })}
              </div>
            </div>

            {/* Tags Filter */}
            <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
              <div className="flex items-center justify-between mb-4">
                <h3 className="font-medium text-gray-800 dark:text-gray-200">
                  {tFilter("tags")}
                </h3>
                {selectedTags.length > 0 && (
                  <button
                    onClick={handleClearTags}
                    className="text-xs text-violet-600 dark:text-violet-400 hover:underline"
                  >
                    {tFilter("clearAll")}
                  </button>
                )}
              </div>

              {selectedTags.length > 0 && (
                <p className="text-xs text-gray-500 dark:text-gray-400 mb-3">
                  {tFilter("selectedCount", { count: selectedTags.length })}
                </p>
              )}

              <div className="flex flex-wrap gap-2 max-h-[30vh] overflow-y-auto">
                {tags.length === 0 ? (
                  <p className="text-sm text-gray-400">{tFilter("noTags")}</p>
                ) : (
                  tags.map((tag) => {
                    const isSelected = selectedTags.includes(tag.id);
                    return (
                      <button
                        key={tag.id}
                        onClick={() => handleTagClick(tag.id)}
                        className={`px-3 py-1.5 rounded-full text-xs font-medium transition-all
                                   ${
                                     isSelected
                                       ? "bg-violet-400/90 text-white"
                                       : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300 hover:bg-violet-100/80 dark:hover:bg-violet-900/20"
                                   }`}
                        style={isSelected && tag.color ? { backgroundColor: tag.color } : {}}
                      >
                        {getTagName(tag)}
                      </button>
                    );
                  })
                )}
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
