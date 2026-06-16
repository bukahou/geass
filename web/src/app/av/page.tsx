"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { Film, TrendingUp, Heart, Clock, Search, Tag as TagIcon, X, User } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media";
import { AvCard } from "@/components/av";
import {
  listAv,
  searchAv,
  getAvById,
  incrementAvView,
  getAvActresses,
  type Av,
} from "@/api/av";
import { getAvUsedTags } from "@/api/tag";
import { avDetailToMediaItem, type MediaItemBase } from "@/utils/mediaAdapter";
import { buildCoverUrl } from "@/utils/media-url";
import { usePlayerStore } from "@/store/playerStore";
import type { Tag } from "@/types/media";
import { useAuthStore, useHasRole } from "@/store/authStore";

type SortType = "release" | "view" | "favorite";

const sortOptions: { key: SortType; icon: typeof Clock }[] = [
  { key: "release", icon: Clock },
  { key: "view", icon: TrendingUp },
  { key: "favorite", icon: Heart },
];

export default function AvPage() {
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
  const [avList, setAvList] = useState<Av[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);

  // 搜索状态
  const [searchKeyword, setSearchKeyword] = useState("");
  const [isSearching, setIsSearching] = useState(false);
  const [searchMode, setSearchMode] = useState(false);

  // 标签状态
  const [tags, setTags] = useState<Tag[]>([]);
  const [selectedTag, setSelectedTag] = useState<number | null>(null);
  const [isTagLoading, setIsTagLoading] = useState(false);
  const [tagMode, setTagMode] = useState(false);

  // 演员状态
  const [actresses, setActresses] = useState<string[]>([]);
  const [selectedActress, setSelectedActress] = useState<string | null>(null);
  const [isActressLoading, setIsActressLoading] = useState(false);
  const [actressMode, setActressMode] = useState(false);

  // 详情弹窗状态
  const [selectedItem, setSelectedItem] = useState<MediaItemBase | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

  // 无限滚动
  const loadMoreRef = useRef<HTMLDivElement>(null);
  const isLoadingRef = useRef(false);

  // 加载数据
  // 当前详情的播放 URL 表 (av 单视频, 只有第 1 集), 播放时写入 playerStore
  const episodeUrlsRef = useRef<Map<number, string>>(new Map());

  const loadData = useCallback(
    async (pageNum: number, sort: SortType, append = false) => {
      if (isLoadingRef.current) return;
      isLoadingRef.current = true;
      setIsLoading(true);
      try {
        const pageSize = 24;
        // 新 BFF: order 即 sortBy (release/view/favorite), 返回裸 AvPage
        const pageData = await listAv({ order: sort, page: pageNum, pageSize });
        const list = pageData?.list ?? [];
        if (list.length > 0) {
          if (append) {
            // 去重：过滤掉已存在的项目
            setAvList((prev) => {
              const existingIds = new Set(prev.map((item) => item.id));
              const newItems = list.filter((item) => !existingIds.has(item.id));
              return [...prev, ...newItems];
            });
          } else {
            setAvList(list);
          }
          setHasMore(list.length === pageSize);
        }
      } catch (error) {
        console.error("Load AV list failed:", error);
      } finally {
        setIsLoading(false);
        isLoadingRef.current = false;
      }
    },
    []
  );

  // 无限滚动 IntersectionObserver
  useEffect(() => {
    if (searchMode || tagMode || actressMode) return;
    // 需要有数据才能设置observer
    if (avList.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoadingRef.current) {
          const nextPage = page + 1;
          setPage(nextPage);
          loadData(nextPage, sortBy, true);
        }
      },
      { threshold: 0.1, rootMargin: "100px" }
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
  }, [hasMore, page, sortBy, searchMode, tagMode, actressMode, avList.length, loadData]);

  // 搜索
  const handleSearch = useCallback(async () => {
    if (!searchKeyword.trim()) {
      setSearchMode(false);
      loadData(1, sortBy);
      return;
    }

    setIsSearching(true);
    setSearchMode(true);
    try {
      const pageData = await searchAv({ keyword: searchKeyword.trim(), page: 1, pageSize: 50 });
      const list = pageData?.list ?? [];
      if (list.length > 0) {
        setAvList(list);
        setHasMore(false);
      }
    } catch (error) {
      console.error("Search AV failed:", error);
    } finally {
      setIsSearching(false);
    }
  }, [searchKeyword, sortBy, loadData]);

  // 按女优搜索
  const handleSearchByActress = useCallback(async (actress: string) => {
    setSearchKeyword(actress);
    setIsSearching(true);
    setSearchMode(true);
    try {
      const pageData = await listAv({ actress, page: 1, pageSize: 50 });
      const list = pageData?.list ?? [];
      if (list.length > 0) {
        setAvList(list);
        setHasMore(false);
      }
    } catch (error) {
      console.error("Search by actress failed:", error);
    } finally {
      setIsSearching(false);
    }
  }, []);

  // 加载标签和演员列表（需要有权限才加载）
  useEffect(() => {
    if (authLoading || !isAuthenticated || !hasAccess) return;

    async function fetchTags() {
      try {
        const response = await getAvUsedTags();
        const tagList = (response as any)?.data || response;
        setTags(Array.isArray(tagList) ? tagList : []);
      } catch (error) {
        console.error("Failed to load AV tags:", error);
      }
    }

    async function fetchActresses() {
      try {
        const response = await getAvActresses();
        const actressList = (response as any)?.data || response;
        setActresses(Array.isArray(actressList) ? actressList : []);
      } catch (error) {
        console.error("Failed to load actresses:", error);
      }
    }

    fetchTags();
    fetchActresses();
  }, [authLoading, isAuthenticated, hasAccess]);

  // 鉴权检查：未登录或权限不足时重定向
  useEffect(() => {
    if (!authLoading && (!isAuthenticated || !hasAccess)) {
      router.push("/");
    }
  }, [authLoading, isAuthenticated, hasAccess, router]);

  // 初始加载（需要有权限才加载）
  useEffect(() => {
    if (authLoading || !isAuthenticated || !hasAccess) return;
    loadData(1, sortBy);
  }, [sortBy, loadData, authLoading, isAuthenticated, hasAccess]);

  // 排序变化
  const handleSortChange = useCallback((sort: SortType) => {
    setSortBy(sort);
    setPage(1);
    setSearchMode(false);
    setTagMode(false);
    setSelectedTag(null);
    setActressMode(false);
    setSelectedActress(null);
    setSearchKeyword("");
  }, []);

  // 按标签筛选
  const handleTagClick = useCallback(async (tagId: number) => {
    // 如果点击已选中的标签，则取消筛选
    if (selectedTag === tagId) {
      setSelectedTag(null);
      setTagMode(false);
      loadData(1, sortBy);
      return;
    }

    setSelectedTag(tagId);
    setTagMode(true);
    setSearchMode(false);
    setActressMode(false);
    setSelectedActress(null);
    setSearchKeyword("");
    setIsTagLoading(true);

    try {
      const pageData = await listAv({ tag: String(tagId), page: 1, pageSize: 50 });
      const list = pageData?.list ?? [];
      if (list.length > 0) {
        setAvList(list);
        setHasMore(false);
      }
    } catch (error) {
      console.error("Filter by tag failed:", error);
    } finally {
      setIsTagLoading(false);
    }
  }, [selectedTag, sortBy, loadData]);

  // 清除标签筛选
  const handleClearTag = useCallback(() => {
    setSelectedTag(null);
    setTagMode(false);
    loadData(1, sortBy);
  }, [sortBy, loadData]);

  // 按演员筛选
  const handleActressClick = useCallback(async (actress: string) => {
    // 如果点击已选中的演员，则取消筛选
    if (selectedActress === actress) {
      setSelectedActress(null);
      setActressMode(false);
      loadData(1, sortBy);
      return;
    }

    setSelectedActress(actress);
    setActressMode(true);
    setSearchMode(false);
    setTagMode(false);
    setSelectedTag(null);
    setSearchKeyword("");
    setIsActressLoading(true);

    try {
      const pageData = await listAv({ actress, page: 1, pageSize: 50 });
      const list = pageData?.list ?? [];
      if (list.length > 0) {
        setAvList(list);
        setHasMore(false);
      }
    } catch (error) {
      console.error("Filter by actress failed:", error);
    } finally {
      setIsActressLoading(false);
    }
  }, [selectedActress, sortBy, loadData]);

  // 清除演员筛选
  const handleClearActress = useCallback(() => {
    setSelectedActress(null);
    setActressMode(false);
    loadData(1, sortBy);
  }, [sortBy, loadData]);

  // 打开详情弹窗 - 获取完整详情（包含标签）
  const handleCardClick = useCallback(async (av: Av) => {
    try {
      const detail = await getAvById(av.id); // AvDetail { av, url, tagIds }
      // tagIds → 标签名 (用已加载的 tags 字典, 兼容映射后 nameCn=name)
      const tagNames = detail.tagIds
        .map((id) => tags.find((t) => t.id === id))
        .map((t) => (t ? (locale === "zh" ? t.nameCn : t.nameJp) : undefined))
        .filter((n): n is string => !!n);
      // av 单视频: 唯一播放 URL 存为第 1 集
      episodeUrlsRef.current = new Map([[1, detail.url]]);
      const mediaItem = avDetailToMediaItem(detail, tagNames);
      mediaItem.imageURL = buildCoverUrl(detail.av.coverUrl, "av");
      setSelectedItem(mediaItem);
      setIsDetailOpen(true);
    } catch (error) {
      console.error("Failed to fetch AV details:", error);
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
      incrementAvView(item.id).catch(() => {}); // 观看 +1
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

  // 回车搜索
  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent) => {
      if (e.key === "Enter") {
        handleSearch();
      }
    },
    [handleSearch]
  );

  // 清除搜索
  const handleClearSearch = useCallback(() => {
    setSearchKeyword("");
    setSearchMode(false);
    setTagMode(false);
    setSelectedTag(null);
    setActressMode(false);
    setSelectedActress(null);
    loadData(1, sortBy);
  }, [sortBy, loadData]);

  const sortLabels: Record<SortType, string> = {
    release: tFilter("latest"),
    view: tFilter("mostViewed"),
    favorite: tFilter("mostFavorited"),
  };

  // 根据语言获取标签名称
  const getTagName = (tag: Tag) => {
    if (locale === "zh") return tag.nameCn || tag.nameJp || tag.nameEn || "";
    return tag.nameJp || tag.nameCn || tag.nameEn || "";
  };

  // 获取当前选中标签的名称
  const getSelectedTagName = () => {
    if (!selectedTag) return "";
    const tag = tags.find((t) => t.id === selectedTag);
    return tag ? getTagName(tag) : "";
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
        <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-sky-400/90 to-indigo-400/90 flex items-center justify-center">
          <Film className="w-6 h-6 text-white" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">
            {tNav("av") || "AV"}
          </h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {locale === "zh" ? "成人视频内容" : "アダルトビデオ"}
          </p>
        </div>
      </div>

      {/* Main Content with Sidebar */}
      <div className="flex gap-6">
        {/* Left: Content Area */}
        <div className="flex-1 min-w-0">
          {/* Filter Bar */}
          {!searchMode && !tagMode && !actressMode && (
            <div className="flex flex-wrap items-center gap-4 mb-6">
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
                                     ? "bg-sky-100/80 dark:bg-sky-900/20 text-sky-700 dark:text-sky-300"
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

          {/* Search Result Header */}
          {searchMode && (
            <div className="mb-6">
              <h2 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
                {locale === "zh" ? `搜索结果: "${searchKeyword}"` : `検索結果: "${searchKeyword}"`}
                <span className="ml-2 text-sm font-normal text-gray-500">
                  ({avList.length} {locale === "zh" ? "个结果" : "件"})
                </span>
              </h2>
            </div>
          )}

          {/* Tag Filter Result Header */}
          {tagMode && selectedTag && (
            <div className="mb-6">
              <h2 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
                {locale === "zh" ? `标签筛选: "${getSelectedTagName()}"` : `タグ: "${getSelectedTagName()}"`}
                <span className="ml-2 text-sm font-normal text-gray-500">
                  ({avList.length} {locale === "zh" ? "个结果" : "件"})
                </span>
              </h2>
            </div>
          )}

          {/* Actress Filter Result Header */}
          {actressMode && selectedActress && (
            <div className="mb-6">
              <h2 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
                {locale === "zh" ? `演员筛选: "${selectedActress}"` : `女優: "${selectedActress}"`}
                <span className="ml-2 text-sm font-normal text-gray-500">
                  ({avList.length} {locale === "zh" ? "个结果" : "件"})
                </span>
              </h2>
            </div>
          )}

          {/* Content */}
          {(isLoading || isSearching || isTagLoading || isActressLoading) && avList.length === 0 ? (
            <div className="flex justify-center py-16">
              <LoadingSpinner size="lg" />
            </div>
          ) : avList.length === 0 ? (
            <div className="text-center py-16">
              <Film className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
              <p className="text-gray-500 dark:text-gray-400">{tCommon("noData")}</p>
            </div>
          ) : (
            <>
              {/* AV Grid - 更紧凑的布局 */}
              <div className="grid grid-cols-3 sm:grid-cols-4 md:grid-cols-5 lg:grid-cols-6 gap-3">
                {avList.map((av) => (
                  <AvCard
                    key={av.id}
                    item={av}
                    onClick={() => handleCardClick(av)}
                  />
                ))}
              </div>

              {/* 无限滚动触发器 */}
              {!searchMode && !tagMode && !actressMode && (
                <div ref={loadMoreRef} className="flex justify-center py-8">
                  {isLoading && hasMore && (
                    <LoadingSpinner size="md" />
                  )}
                  {!hasMore && avList.length > 0 && (
                    <p className="text-sm text-gray-400 dark:text-gray-500">
                      {tCommon("noMoreData")}
                    </p>
                  )}
                </div>
              )}
            </>
          )}
        </div>

        {/* Right: Sidebar */}
        <div className="w-72 flex-shrink-0 hidden lg:block">
          {/* 添加顶部间距，与左侧排序栏对齐 */}
          <div className={`sticky top-24 space-y-4 ${!searchMode && !tagMode && !actressMode ? "mt-[52px]" : ""}`}>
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
                  id="av-search-input"
                  type="text"
                  value={searchKeyword}
                  onChange={(e) => setSearchKeyword(e.target.value)}
                  onKeyDown={handleKeyDown}
                  placeholder={locale === "zh" ? "番号、女优..." : "番号、女優..."}
                  className="w-full pl-3 pr-8 py-2 rounded-lg border border-gray-200 dark:border-gray-600
                           bg-gray-50 dark:bg-gray-700 text-gray-800 dark:text-gray-200 text-sm
                           focus:outline-none focus:ring-2 focus:ring-sky-400 dark:focus:ring-sky-400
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
              <button
                onClick={handleSearch}
                disabled={isSearching}
                className="w-full mt-2 px-4 py-2 bg-gradient-to-r from-sky-400/90 to-indigo-400/90 hover:from-sky-400 hover:to-indigo-400 text-white text-sm font-medium rounded-lg transition-all disabled:opacity-50"
              >
                {isSearching ? tCommon("loading") : tFilter("search")}
              </button>
            </div>

            {/* Tags Filter */}
            <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
              <div className="flex items-center justify-between mb-4">
                <h3 className="font-medium text-gray-800 dark:text-gray-200 flex items-center gap-2">
                  <TagIcon className="w-4 h-4" />
                  {tFilter("tags")}
                </h3>
                {selectedTag && (
                  <button
                    onClick={handleClearTag}
                    className="text-xs text-sky-600 dark:text-sky-400 hover:underline flex items-center gap-1"
                  >
                    <X className="w-3 h-3" />
                    {tFilter("clearAll")}
                  </button>
                )}
              </div>

              <div className="flex flex-wrap gap-2 max-h-[30vh] overflow-y-auto">
                {tags.length === 0 ? (
                  <p className="text-sm text-gray-400">{tFilter("noTags")}</p>
                ) : (
                  tags.map((tag) => {
                    const isSelected = selectedTag === tag.id;
                    return (
                      <button
                        key={tag.id}
                        onClick={() => handleTagClick(tag.id)}
                        disabled={isTagLoading}
                        className={`px-3 py-1.5 rounded-full text-xs font-medium transition-all
                                   ${
                                     isSelected
                                       ? "bg-sky-400/90 text-white"
                                       : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300 hover:bg-sky-100/80 dark:hover:bg-sky-900/20"
                                   }
                                   ${isTagLoading ? "opacity-50 cursor-wait" : ""}`}
                      >
                        {getTagName(tag)}
                      </button>
                    );
                  })
                )}
              </div>
            </div>

            {/* Actress Filter */}
            <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
              <div className="flex items-center justify-between mb-4">
                <h3 className="font-medium text-gray-800 dark:text-gray-200 flex items-center gap-2">
                  <User className="w-4 h-4" />
                  {locale === "zh" ? "演员" : "女優"}
                </h3>
                {selectedActress && (
                  <button
                    onClick={handleClearActress}
                    className="text-xs text-sky-600 dark:text-sky-400 hover:underline flex items-center gap-1"
                  >
                    <X className="w-3 h-3" />
                    {tFilter("clearAll")}
                  </button>
                )}
              </div>

              <div className="flex flex-wrap gap-2 max-h-[30vh] overflow-y-auto">
                {actresses.length === 0 ? (
                  <p className="text-sm text-gray-400">
                    {locale === "zh" ? "暂无演员" : "女優がありません"}
                  </p>
                ) : (
                  actresses.map((actress) => {
                    const isSelected = selectedActress === actress;
                    return (
                      <button
                        key={actress}
                        onClick={() => handleActressClick(actress)}
                        disabled={isActressLoading}
                        className={`px-3 py-1.5 rounded-full text-xs font-medium transition-all
                                   ${
                                     isSelected
                                       ? "bg-sky-400/90 text-white"
                                       : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-300 hover:bg-sky-100/80 dark:hover:bg-sky-900/20"
                                   }
                                   ${isActressLoading ? "opacity-50 cursor-wait" : ""}`}
                      >
                        {actress}
                      </button>
                    );
                  })
                )}
              </div>
            </div>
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
