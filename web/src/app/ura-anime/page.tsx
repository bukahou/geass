"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { PlayCircle, TrendingUp, Heart, Clock, Search, X } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { MediaCard, MediaGrid, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media";
import {
  listUraAnime,
  searchUraAnime,
  getUraAnimeById,
  incrementUraAnimeView,
  type UraAnime,
} from "@/api/ura-anime";
import { getUraAnimeUsedTags } from "@/api/tag";
import { uraAnimeDetailToMediaItem, type MediaItemBase } from "@/utils/mediaAdapter";
import { buildCoverUrl } from "@/utils/media-url";
import { usePlayerStore } from "@/store/playerStore";
import type { BaseMediaInfo, Tag } from "@/types/media";
import { useAuthStore, useHasRole } from "@/store/authStore";

type SortType = "release" | "view" | "favorite";

const sortOptions: { key: SortType; icon: typeof Clock }[] = [
  { key: "release", icon: Clock },
  { key: "view", icon: TrendingUp },
  { key: "favorite", icon: Heart },
];

// 年份选项: 硬编码近 13 年 (覆盖在用最早 2014, 跟随当前年滚动)。筛选走 listUraAnime({year})。
function generateYearOptions(): string[] {
  const cur = new Date().getFullYear();
  return Array.from({ length: 13 }, (_, i) => String(cur - i));
}

// 将 UraAnime 转换为 BaseMediaInfo 用于 MediaCard
function uraAnimeToBaseMedia(ura: UraAnime): BaseMediaInfo {
  return {
    id: ura.id,
    cnName: ura.titleJp, // 生成类型仅 titleJp (无 titleCn)
    jpName: ura.titleJp,
    imageURL: buildCoverUrl(ura.coverUrl, "ura_anime"),
    viewCount: ura.viewCount ?? 0,
    favoriteCount: ura.favoriteCount ?? 0,
  };
}

export default function UraAnimePage() {
  const router = useRouter();
  const locale = useLocale();
  const tNav = useTranslations("nav");
  const tFilter = useTranslations("filter");
  const tCommon = useTranslations("common");

  // 鉴权检查：需要 role >= 2
  const { isAuthenticated, isLoading: authLoading } = useAuthStore();
  const hasAccess = useHasRole(2);

  const [sortBy, setSortBy] = useState<SortType>("release");
  const [isLoading, setIsLoading] = useState(false);
  const [uraAnimeList, setUraAnimeList] = useState<UraAnime[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);

  // 搜索状态
  const [searchKeyword, setSearchKeyword] = useState("");
  const [searchMode, setSearchMode] = useState(false);

  // 标签状态
  const [tags, setTags] = useState<Tag[]>([]);
  const [selectedTagId, setSelectedTagId] = useState<number | null>(null);
  const [tagMode, setTagMode] = useState(false);

  // 发售年份状态 (硬编码近 13 年, 不查后端)
  const [yearList] = useState<string[]>(() => generateYearOptions());
  const [selectedYear, setSelectedYear] = useState<string | null>(null);
  const [yearMode, setYearMode] = useState(false);

  // 详情弹窗状态
  const [selectedItem, setSelectedItem] = useState<MediaItemBase | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

  // 无限滚动 ref
  const loadMoreRef = useRef<HTMLDivElement>(null);

  // 单视频播放 URL 表 (只第 1 集), 播放时写入 playerStore
  const episodeUrlsRef = useRef<Map<number, string>>(new Map());

  // 加载标签和年份（需要有权限才加载）
  useEffect(() => {
    if (authLoading || !isAuthenticated || !hasAccess) return;

    getUraAnimeUsedTags()
      .then((res: any) => {
        const tagsData = res?.data || res || [];
        setTags(Array.isArray(tagsData) ? tagsData : []);
      })
      .catch(console.error);
  }, [authLoading, isAuthenticated, hasAccess]);

  // 加载数据
  const loadData = useCallback(
    async (pageNum: number, sort: SortType, append = false) => {
      setIsLoading(true);
      try {
        const pageData = await listUraAnime({ order: sort, page: pageNum, pageSize: 24 });
        const list = pageData?.list ?? [];
        if (list.length > 0) {
          if (append) {
            setUraAnimeList((prev) => {
              const existingIds = new Set(prev.map((item) => item.id));
              const newItems = list.filter((item) => !existingIds.has(item.id));
              return [...prev, ...newItems];
            });
          } else {
            setUraAnimeList(list);
          }
          setHasMore(list.length === 24);
        }
      } catch (error) {
        console.error("Load UraAnime list failed:", error);
      } finally {
        setIsLoading(false);
      }
    },
    []
  );

  // 加载搜索结果
  const loadSearchData = useCallback(
    async (keyword: string, pageNum: number, append = false) => {
      setIsLoading(true);
      try {
        const pageData = await searchUraAnime({ keyword, page: pageNum, pageSize: 24 });
        const list = pageData?.list ?? [];
        if (list.length > 0) {
          if (append) {
            setUraAnimeList((prev) => {
              const existingIds = new Set(prev.map((item) => item.id));
              const newItems = list.filter((item: UraAnime) => !existingIds.has(item.id));
              return [...prev, ...newItems];
            });
          } else {
            setUraAnimeList(list);
          }
          setHasMore(list.length === 24);
        }
      } catch (error) {
        console.error("Search UraAnime failed:", error);
      } finally {
        setIsLoading(false);
      }
    },
    []
  );

  // 加载标签结果
  const loadTagData = useCallback(
    async (tagId: number, pageNum: number, append = false) => {
      setIsLoading(true);
      try {
        const pageData = await listUraAnime({ tag: String(tagId), page: pageNum, pageSize: 24 });
        const list = pageData?.list ?? [];
        if (list.length > 0) {
          if (append) {
            setUraAnimeList((prev) => {
              const existingIds = new Set(prev.map((item) => item.id));
              const newItems = list.filter((item: UraAnime) => !existingIds.has(item.id));
              return [...prev, ...newItems];
            });
          } else {
            setUraAnimeList(list);
          }
          setHasMore(list.length === 24);
        }
      } catch (error) {
        console.error("Load UraAnime by tag failed:", error);
      } finally {
        setIsLoading(false);
      }
    },
    []
  );

  // 加载年份结果
  const loadYearData = useCallback(
    async (year: string, pageNum: number, append = false) => {
      setIsLoading(true);
      try {
        const pageData = await listUraAnime({ year, page: pageNum, pageSize: 24 });
        const list = pageData?.list ?? [];
        if (list.length > 0) {
          if (append) {
            setUraAnimeList((prev) => {
              const existingIds = new Set(prev.map((item) => item.id));
              const newItems = list.filter((item: UraAnime) => !existingIds.has(item.id));
              return [...prev, ...newItems];
            });
          } else {
            setUraAnimeList(list);
          }
          setHasMore(list.length === 24);
        }
      } catch (error) {
        console.error("Load UraAnime by year failed:", error);
      } finally {
        setIsLoading(false);
      }
    },
    []
  );

  // 鉴权检查：未登录或权限不足时重定向
  useEffect(() => {
    if (!authLoading && (!isAuthenticated || !hasAccess)) {
      router.push("/");
    }
  }, [authLoading, isAuthenticated, hasAccess, router]);

  // 初始加载（需要有权限才加载）
  useEffect(() => {
    if (authLoading || !isAuthenticated || !hasAccess) return;
    if (!searchMode && !tagMode && !yearMode) {
      loadData(1, sortBy);
    }
  }, [sortBy, loadData, searchMode, tagMode, yearMode, authLoading, isAuthenticated, hasAccess]);

  // 无限滚动
  useEffect(() => {
    if (searchMode || tagMode || yearMode) return;
    if (uraAnimeList.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading) {
          const nextPage = page + 1;
          setPage(nextPage);
          loadData(nextPage, sortBy, true);
        }
      },
      { threshold: 0.1 }
    );

    if (loadMoreRef.current) {
      observer.observe(loadMoreRef.current);
    }

    return () => observer.disconnect();
  }, [hasMore, page, sortBy, searchMode, tagMode, yearMode, uraAnimeList.length, loadData, isLoading]);

  // 搜索模式无限滚动
  useEffect(() => {
    if (!searchMode || !searchKeyword) return;
    if (uraAnimeList.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading) {
          const nextPage = page + 1;
          setPage(nextPage);
          loadSearchData(searchKeyword, nextPage, true);
        }
      },
      { threshold: 0.1 }
    );

    if (loadMoreRef.current) {
      observer.observe(loadMoreRef.current);
    }

    return () => observer.disconnect();
  }, [searchMode, searchKeyword, hasMore, page, uraAnimeList.length, loadSearchData, isLoading]);

  // 标签模式无限滚动
  useEffect(() => {
    if (!tagMode || !selectedTagId) return;
    if (uraAnimeList.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading) {
          const nextPage = page + 1;
          setPage(nextPage);
          loadTagData(selectedTagId, nextPage, true);
        }
      },
      { threshold: 0.1 }
    );

    if (loadMoreRef.current) {
      observer.observe(loadMoreRef.current);
    }

    return () => observer.disconnect();
  }, [tagMode, selectedTagId, hasMore, page, uraAnimeList.length, loadTagData, isLoading]);

  // 系列模式无限滚动
  useEffect(() => {
    if (!yearMode || !selectedYear) return;
    if (uraAnimeList.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading) {
          const nextPage = page + 1;
          setPage(nextPage);
          loadYearData(selectedYear, nextPage, true);
        }
      },
      { threshold: 0.1 }
    );

    if (loadMoreRef.current) {
      observer.observe(loadMoreRef.current);
    }

    return () => observer.disconnect();
  }, [yearMode, selectedYear, hasMore, page, uraAnimeList.length, loadYearData, isLoading]);

  // 排序变化
  const handleSortChange = useCallback((sort: SortType) => {
    setSortBy(sort);
    setPage(1);
    setSearchMode(false);
    setTagMode(false);
    setYearMode(false);
    setSelectedTagId(null);
    setSelectedYear(null);
    setSearchKeyword("");
  }, []);

  // 搜索
  const handleSearch = useCallback(() => {
    if (!searchKeyword.trim()) return;

    setSearchMode(true);
    setTagMode(false);
    setYearMode(false);
    setSelectedTagId(null);
    setSelectedYear(null);
    setPage(1);
    loadSearchData(searchKeyword.trim(), 1, false);
  }, [searchKeyword, loadSearchData]);

  // 清除搜索
  const handleClearSearch = useCallback(() => {
    setSearchMode(false);
    setYearMode(false);
    setSelectedYear(null);
    setSearchKeyword("");
    setPage(1);
    loadData(1, sortBy, false);
  }, [sortBy, loadData]);

  // 标签点击
  const handleTagClick = useCallback(
    (tagId: number) => {
      if (selectedTagId === tagId) {
        // 取消选择
        setTagMode(false);
        setSelectedTagId(null);
        setPage(1);
        loadData(1, sortBy, false);
      } else {
        // 选择标签
        setTagMode(true);
        setSearchMode(false);
        setYearMode(false);
        setSearchKeyword("");
        setSelectedTagId(tagId);
        setSelectedYear(null);
        setPage(1);
        loadTagData(tagId, 1, false);
      }
    },
    [selectedTagId, sortBy, loadData, loadTagData]
  );

  // 年份点击
  const handleYearClick = useCallback(
    (year: string) => {
      if (selectedYear === year) {
        // 取消选择
        setYearMode(false);
        setSelectedYear(null);
        setPage(1);
        loadData(1, sortBy, false);
      } else {
        // 选择系列
        setYearMode(true);
        setSearchMode(false);
        setTagMode(false);
        setSearchKeyword("");
        setSelectedYear(year);
        setSelectedTagId(null);
        setPage(1);
        loadYearData(year, 1, false);
      }
    },
    [selectedYear, sortBy, loadData, loadYearData]
  );

  // 打开详情弹窗 - 新 BFF 一次带回 url + tagIds
  const handleCardClick = useCallback(async (ura: UraAnime) => {
    try {
      const detail = await getUraAnimeById(ura.id); // UraAnimeDetail { uraAnime, url, tagIds }
      const tagNames = detail.tagIds
        .map((id) => tags.find((t) => t.id === id))
        .map((t) => (t ? (locale === "zh" ? t.nameCn : t.nameJp) : undefined))
        .filter((n): n is string => !!n);
      episodeUrlsRef.current = new Map([[1, detail.url]]); // 单视频
      const mediaItem = uraAnimeDetailToMediaItem(detail, tagNames);
      mediaItem.imageURL = buildCoverUrl(detail.uraAnime.coverUrl, "ura_anime");
      setSelectedItem(mediaItem);
      setIsDetailOpen(true);
    } catch (error) {
      console.error("Failed to fetch UraAnime details:", error);
    }
  }, [tags, locale]);

  // 关闭详情弹窗
  const handleCloseDetail = useCallback(() => {
    setIsDetailOpen(false);
    setSelectedItem(null);
  }, []);

  // 处理播放
  const handlePlay = useCallback(
    (item: MediaItemBase, episode: number) => {
      const urls = episodeUrlsRef.current;
      usePlayerStore.getState().setEpisodeUrls(urls);
      incrementUraAnimeView(item.id).catch(() => {});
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

  // 鉴权加载中或无权限时显示加载状态
  if (authLoading || !isAuthenticated || !hasAccess) {
    return (
      <div className="flex justify-center items-center min-h-[60vh]">
        <LoadingSpinner size="lg" />
      </div>
    );
  }

  return (
    <div className="max-w-7xl mx-auto px-4 py-8">
      {/* Page Header */}
      <div className="flex items-center gap-3 mb-8">
        <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-rose-400/90 to-amber-400/90 flex items-center justify-center">
          <PlayCircle className="w-6 h-6 text-white" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">
            {tNav("uraAnime")}
          </h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {locale === "zh" ? "成人向动画内容" : "成人向けアニメコンテンツ"}
          </p>
        </div>
      </div>

      {/* Filter Bar */}
      {!searchMode && !tagMode && !yearMode && (
        <div className="flex flex-wrap items-center gap-4 mb-8">
          <span className="text-sm text-gray-500 dark:text-gray-400">
            {tFilter("sortBy")}:
          </span>
          <div className="flex gap-2">
            {sortOptions.map((option) => {
              const Icon = option.icon;
              const isActive = sortBy === option.key;
              return (
                <button
                  key={option.key}
                  onClick={() => handleSortChange(option.key)}
                  className={`flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-medium
                             transition-all duration-200
                             ${
                               isActive
                                 ? "bg-rose-100/80 dark:bg-rose-900/20 text-rose-700 dark:text-rose-300"
                                 : "bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-700"
                             }`}
                >
                  <Icon className="w-4 h-4" />
                  {sortLabels[option.key]}
                </button>
              );
            })}
          </div>
        </div>
      )}

      {/* Main Content with Sidebar */}
      <div className="flex gap-8">
        {/* Content Area */}
        <div className="flex-1">
          {/* Search/Tag/Year Mode Header */}
          {(searchMode || tagMode || yearMode) && (
            <div className="flex items-center gap-4 mb-6">
              <button
                onClick={() => {
                  setSearchMode(false);
                  setTagMode(false);
                  setYearMode(false);
                  setSelectedTagId(null);
                  setSelectedYear(null);
                  setSearchKeyword("");
                  setPage(1);
                  loadData(1, sortBy, false);
                }}
                className="flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-medium bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-700 transition-colors"
              >
                <X className="w-4 h-4" />
                {locale === "zh" ? "返回" : "戻る"}
              </button>
              <span className="text-gray-500 dark:text-gray-400">
                {searchMode && (
                  <>
                    {locale === "zh" ? "搜索结果: " : "検索結果: "}
                    <span className="font-medium text-gray-800 dark:text-gray-200">
                      {searchKeyword}
                    </span>
                  </>
                )}
                {tagMode && selectedTagId && (
                  <>
                    {locale === "zh" ? "标签: " : "タグ: "}
                    <span className="font-medium text-gray-800 dark:text-gray-200">
                      {tags.find((t) => t.id === selectedTagId)?.nameCn ||
                        tags.find((t) => t.id === selectedTagId)?.nameJp}
                    </span>
                  </>
                )}
                {yearMode && selectedYear && (
                  <>
                    {locale === "zh" ? "发售年份: " : "発売年: "}
                    <span className="font-medium text-gray-800 dark:text-gray-200">
                      {selectedYear}
                    </span>
                  </>
                )}
              </span>
            </div>
          )}

          {/* Content Grid */}
          {isLoading && uraAnimeList.length === 0 ? (
            <div className="flex justify-center py-16">
              <LoadingSpinner size="lg" />
            </div>
          ) : uraAnimeList.length === 0 ? (
            <div className="text-center py-16">
              <PlayCircle className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
              <p className="text-gray-500 dark:text-gray-400">{tCommon("noData")}</p>
            </div>
          ) : (
            <>
              <MediaGrid>
                {uraAnimeList.map((ura) => (
                  <MediaCard
                    key={ura.id}
                    item={uraAnimeToBaseMedia(ura)}
                    onClick={() => handleCardClick(ura)}
                  />
                ))}
              </MediaGrid>

              {/* Infinite Scroll Trigger */}
              {hasMore && (
                <div ref={loadMoreRef} className="flex justify-center py-8">
                  {isLoading && <LoadingSpinner size="md" />}
                </div>
              )}
            </>
          )}
        </div>

        {/* Sidebar */}
        <div className="w-72 flex-shrink-0 hidden lg:block">
          <div className={`sticky top-24 space-y-4 ${!searchMode && !tagMode && !yearMode ? "mt-[52px]" : ""}`}>
            {/* Search Box */}
            <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
              <h3 className="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {locale === "zh" ? "搜索" : "検索"}
              </h3>
              <div className="flex gap-2">
                <input
                  type="text"
                  value={searchKeyword}
                  onChange={(e) => setSearchKeyword(e.target.value)}
                  onKeyDown={(e) => e.key === "Enter" && handleSearch()}
                  placeholder={locale === "zh" ? "输入关键词..." : "キーワードを入力..."}
                  className="flex-1 px-3 py-2 rounded-lg bg-gray-100 dark:bg-gray-700 text-gray-800 dark:text-gray-200 text-sm focus:outline-none focus:ring-2 focus:ring-rose-400"
                />
                {searchMode ? (
                  <button
                    onClick={handleClearSearch}
                    className="p-2 rounded-lg bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-600"
                  >
                    <X className="w-5 h-5" />
                  </button>
                ) : (
                  <button
                    onClick={handleSearch}
                    className="p-2 rounded-lg bg-rose-400/90 text-white hover:bg-rose-500"
                  >
                    <Search className="w-5 h-5" />
                  </button>
                )}
              </div>
            </div>

            {/* Tags Filter */}
            {tags.length > 0 && (
              <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
                <h3 className="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                  {locale === "zh" ? "标签" : "タグ"}
                </h3>
                <div className="flex flex-wrap gap-2 max-h-96 overflow-y-auto">
                  {tags.map((tag) => (
                    <button
                      key={tag.id}
                      onClick={() => handleTagClick(tag.id)}
                      className={`px-3 py-1.5 rounded-full text-xs font-medium transition-colors
                        ${
                          selectedTagId === tag.id
                            ? "bg-rose-400/90 text-white"
                            : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-400 hover:bg-rose-100/80 dark:hover:bg-rose-900/20 hover:text-rose-600 dark:hover:text-rose-400"
                        }`}
                    >
                      {locale === "zh" ? tag.nameCn || tag.nameJp : tag.nameJp || tag.nameCn}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Year Filter */}
            {yearList.length > 0 && (
              <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
                <h3 className="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                  {locale === "zh" ? "发售年份" : "発売年"}
                </h3>
                <div className="flex flex-wrap gap-2 max-h-64 overflow-y-auto">
                  {yearList.map((year) => (
                    <button
                      key={year}
                      onClick={() => handleYearClick(year)}
                      className={`px-3 py-1.5 rounded-full text-xs font-medium transition-colors
                        ${
                          selectedYear === year
                            ? "bg-rose-400/90 text-white"
                            : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-400 hover:bg-rose-100/80 dark:hover:bg-rose-900/20 hover:text-rose-600 dark:hover:text-rose-400"
                        }`}
                    >
                      {year}
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* 详情弹窗 */}
      <MediaDetailModal
        item={selectedItem}
        isOpen={isDetailOpen}
        onClose={handleCloseDetail}
        onPlay={handlePlay}
      />
    </div>
  );
}
