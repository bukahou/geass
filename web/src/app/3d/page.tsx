"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { PlayCircle, TrendingUp, Heart, Clock, Search, X } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { MediaCard, MediaGrid, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media";
import {
  rankThreed,
  searchThreed,
  listThreedByTags,
  getThreedDetail,
  incrementThreedView,
  type Threed,
} from "@/api/threed";
import { getThreedUsedTags } from "@/api/tag";
import { threedDetailToMediaItem, type MediaItemBase } from "@/utils/mediaAdapter";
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

const PAGE_SIZE = 24;

function threedToBaseMedia(t: Threed): BaseMediaInfo {
  return {
    id: t.id,
    cnName: t.title,
    jpName: t.title,
    imageURL: buildCoverUrl(t.coverUrl, "threed"),
    viewCount: t.viewCount ?? 0,
    favoriteCount: t.favoriteCount ?? 0,
  };
}

export default function ThreedPage() {
  const router = useRouter();
  const locale = useLocale();
  const tNav = useTranslations("nav");
  const tFilter = useTranslations("filter");
  const tCommon = useTranslations("common");

  // 鉴权: 成人内容需 role >= 2
  const { isAuthenticated, isLoading: authLoading } = useAuthStore();
  const hasAccess = useHasRole(2);

  const [sortBy, setSortBy] = useState<SortType>("release");
  const [isLoading, setIsLoading] = useState(false);
  const [list, setList] = useState<Threed[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);

  const [searchKeyword, setSearchKeyword] = useState("");
  const [searchMode, setSearchMode] = useState(false);

  const [tags, setTags] = useState<Tag[]>([]);
  const [selectedTagId, setSelectedTagId] = useState<number | null>(null);
  const [tagMode, setTagMode] = useState(false);

  const [selectedItem, setSelectedItem] = useState<MediaItemBase | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

  const loadMoreRef = useRef<HTMLDivElement>(null);
  // 分集 num→url 暂存 (多集), 播放时写入 playerStore
  const episodeUrlsRef = useRef<Map<number, string>>(new Map());

  const mergeAppend = (prev: Threed[], incoming: Threed[]) => {
    const ids = new Set(prev.map((x) => x.id));
    return [...prev, ...incoming.filter((x) => !ids.has(x.id))];
  };

  // 加载在用标签
  useEffect(() => {
    if (authLoading || !isAuthenticated || !hasAccess) return;
    getThreedUsedTags()
      .then((res: any) => {
        const data = res?.data || res || [];
        setTags(Array.isArray(data) ? data : []);
      })
      .catch(console.error);
  }, [authLoading, isAuthenticated, hasAccess]);

  const loadData = useCallback(async (pageNum: number, sort: SortType, append = false) => {
    setIsLoading(true);
    try {
      const pageData = await rankThreed({ order: sort as any, page: pageNum, pageSize: PAGE_SIZE });
      const items = pageData?.list ?? [];
      if (items.length > 0) {
        setList((prev) => (append ? mergeAppend(prev, items) : items));
      } else if (!append) {
        setList([]);
      }
      setHasMore(items.length === PAGE_SIZE);
    } catch (error) {
      console.error("Load threed list failed:", error);
    } finally {
      setIsLoading(false);
    }
  }, []);

  const loadSearchData = useCallback(async (keyword: string, pageNum: number, append = false) => {
    setIsLoading(true);
    try {
      const pageData = await searchThreed({ keyword, page: pageNum, pageSize: PAGE_SIZE });
      const items = pageData?.list ?? [];
      setList((prev) => (append ? mergeAppend(prev, items) : items));
      setHasMore(items.length === PAGE_SIZE);
    } catch (error) {
      console.error("Search threed failed:", error);
    } finally {
      setIsLoading(false);
    }
  }, []);

  const loadTagData = useCallback(async (tagId: number, pageNum: number, append = false) => {
    setIsLoading(true);
    try {
      const pageData = await listThreedByTags({ tagIds: [tagId], page: pageNum, pageSize: PAGE_SIZE });
      const items = pageData?.list ?? [];
      setList((prev) => (append ? mergeAppend(prev, items) : items));
      setHasMore(items.length === PAGE_SIZE);
    } catch (error) {
      console.error("Load threed by tag failed:", error);
    } finally {
      setIsLoading(false);
    }
  }, []);

  // 未登录/无权限重定向
  useEffect(() => {
    if (!authLoading && (!isAuthenticated || !hasAccess)) {
      router.push("/");
    }
  }, [authLoading, isAuthenticated, hasAccess, router]);

  // 初始 / 排序加载
  useEffect(() => {
    if (authLoading || !isAuthenticated || !hasAccess) return;
    if (!searchMode && !tagMode) {
      loadData(1, sortBy);
    }
  }, [sortBy, loadData, searchMode, tagMode, authLoading, isAuthenticated, hasAccess]);

  // 无限滚动 (浏览/排序)
  useEffect(() => {
    if (searchMode || tagMode || list.length === 0) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading) {
          const next = page + 1;
          setPage(next);
          loadData(next, sortBy, true);
        }
      },
      { threshold: 0.1 }
    );
    if (loadMoreRef.current) observer.observe(loadMoreRef.current);
    return () => observer.disconnect();
  }, [hasMore, page, sortBy, searchMode, tagMode, list.length, loadData, isLoading]);

  // 搜索模式无限滚动
  useEffect(() => {
    if (!searchMode || !searchKeyword || list.length === 0) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading) {
          const next = page + 1;
          setPage(next);
          loadSearchData(searchKeyword, next, true);
        }
      },
      { threshold: 0.1 }
    );
    if (loadMoreRef.current) observer.observe(loadMoreRef.current);
    return () => observer.disconnect();
  }, [searchMode, searchKeyword, hasMore, page, list.length, loadSearchData, isLoading]);

  // 标签模式无限滚动
  useEffect(() => {
    if (!tagMode || !selectedTagId || list.length === 0) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading) {
          const next = page + 1;
          setPage(next);
          loadTagData(selectedTagId, next, true);
        }
      },
      { threshold: 0.1 }
    );
    if (loadMoreRef.current) observer.observe(loadMoreRef.current);
    return () => observer.disconnect();
  }, [tagMode, selectedTagId, hasMore, page, list.length, loadTagData, isLoading]);

  const handleSortChange = useCallback((sort: SortType) => {
    setSortBy(sort);
    setPage(1);
    setSearchMode(false);
    setTagMode(false);
    setSelectedTagId(null);
    setSearchKeyword("");
  }, []);

  const handleSearch = useCallback(() => {
    if (!searchKeyword.trim()) return;
    setSearchMode(true);
    setTagMode(false);
    setSelectedTagId(null);
    setPage(1);
    loadSearchData(searchKeyword.trim(), 1, false);
  }, [searchKeyword, loadSearchData]);

  const handleClearSearch = useCallback(() => {
    setSearchMode(false);
    setSearchKeyword("");
    setPage(1);
    loadData(1, sortBy, false);
  }, [sortBy, loadData]);

  const handleTagClick = useCallback(
    (tagId: number) => {
      if (selectedTagId === tagId) {
        setTagMode(false);
        setSelectedTagId(null);
        setPage(1);
        loadData(1, sortBy, false);
      } else {
        setTagMode(true);
        setSearchMode(false);
        setSearchKeyword("");
        setSelectedTagId(tagId);
        setPage(1);
        loadTagData(tagId, 1, false);
      }
    },
    [selectedTagId, sortBy, loadData, loadTagData]
  );

  // 详情: 一次带回 episodes(分集 URL) + tagIds
  const handleCardClick = useCallback(
    async (t: Threed) => {
      try {
        const detail = await getThreedDetail({ id: t.id });
        const tagNames = (detail.tagIds ?? [])
          .map((id) => tags.find((tg) => tg.id === id))
          .map((tg) => (tg ? (locale === "zh" ? tg.nameCn : tg.nameJp) : undefined))
          .filter((n): n is string => !!n);
        episodeUrlsRef.current = new Map((detail.episodes ?? []).map((e) => [e.num, e.url]));
        const mediaItem = threedDetailToMediaItem(detail, tagNames);
        mediaItem.imageURL = buildCoverUrl(detail.threed.coverUrl, "threed");
        setSelectedItem(mediaItem);
        setIsDetailOpen(true);
      } catch (error) {
        console.error("Failed to fetch threed details:", error);
      }
    },
    [tags, locale]
  );

  const handleCloseDetail = useCallback(() => {
    setIsDetailOpen(false);
    setSelectedItem(null);
  }, []);

  const handlePlay = useCallback(
    (item: MediaItemBase, episode: number) => {
      const urls = episodeUrlsRef.current;
      usePlayerStore.getState().setEpisodeUrls(urls);
      incrementThreedView({ id: item.id }).catch(() => {});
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

  if (authLoading || !isAuthenticated || !hasAccess) {
    return (
      <div className="flex justify-center items-center min-h-[60vh]">
        <LoadingSpinner size="lg" />
      </div>
    );
  }

  return (
    <div className="max-w-7xl mx-auto px-4 py-8">
      {/* Header */}
      <div className="flex items-center gap-3 mb-8">
        <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-violet-400/90 to-cyan-400/90 flex items-center justify-center">
          <PlayCircle className="w-6 h-6 text-white" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">{tNav("threed")}</h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {locale === "zh" ? "3D CG 视频" : "3D CG 動画"}
          </p>
        </div>
      </div>

      {/* Sort Bar */}
      {!searchMode && !tagMode && (
        <div className="flex flex-wrap items-center gap-4 mb-8">
          <span className="text-sm text-gray-500 dark:text-gray-400">{tFilter("sortBy")}:</span>
          <div className="flex gap-2">
            {sortOptions.map((option) => {
              const Icon = option.icon;
              const isActive = sortBy === option.key;
              return (
                <button
                  key={option.key}
                  onClick={() => handleSortChange(option.key)}
                  className={`flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-medium transition-all duration-200
                    ${
                      isActive
                        ? "bg-violet-100/80 dark:bg-violet-900/20 text-violet-700 dark:text-violet-300"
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

      <div className="flex gap-8">
        {/* Content */}
        <div className="flex-1">
          {(searchMode || tagMode) && (
            <div className="flex items-center gap-4 mb-6">
              <button
                onClick={() => {
                  setSearchMode(false);
                  setTagMode(false);
                  setSelectedTagId(null);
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
                    <span className="font-medium text-gray-800 dark:text-gray-200">{searchKeyword}</span>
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
              </span>
            </div>
          )}

          {isLoading && list.length === 0 ? (
            <div className="flex justify-center py-16">
              <LoadingSpinner size="lg" />
            </div>
          ) : list.length === 0 ? (
            <div className="text-center py-16">
              <PlayCircle className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
              <p className="text-gray-500 dark:text-gray-400">{tCommon("noData")}</p>
            </div>
          ) : (
            <>
              <MediaGrid>
                {list.map((t) => (
                  <MediaCard key={t.id} item={threedToBaseMedia(t)} onClick={() => handleCardClick(t)} />
                ))}
              </MediaGrid>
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
          <div className={`sticky top-24 space-y-4 ${!searchMode && !tagMode ? "mt-[52px]" : ""}`}>
            {/* Search */}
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
                  className="flex-1 px-3 py-2 rounded-lg bg-gray-100 dark:bg-gray-700 text-gray-800 dark:text-gray-200 text-sm focus:outline-none focus:ring-2 focus:ring-violet-400"
                />
                {searchMode ? (
                  <button
                    onClick={handleClearSearch}
                    className="p-2 rounded-lg bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-400 hover:bg-gray-200 dark:hover:bg-gray-600"
                  >
                    <X className="w-5 h-5" />
                  </button>
                ) : (
                  <button onClick={handleSearch} className="p-2 rounded-lg bg-violet-400/90 text-white hover:bg-violet-500">
                    <Search className="w-5 h-5" />
                  </button>
                )}
              </div>
            </div>

            {/* Tags */}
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
                            ? "bg-violet-400/90 text-white"
                            : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-400 hover:bg-violet-100/80 dark:hover:bg-violet-900/20 hover:text-violet-600 dark:hover:text-violet-400"
                        }`}
                    >
                      {locale === "zh" ? tag.nameCn || tag.nameJp : tag.nameJp || tag.nameCn}
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
      </div>

      <MediaDetailModal item={selectedItem} isOpen={isDetailOpen} onClose={handleCloseDetail} onPlay={handlePlay} />
    </div>
  );
}
