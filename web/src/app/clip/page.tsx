"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { useRouter } from "next/navigation";
import { Film, TrendingUp, Heart, Clock, Search, X, Users } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { MediaCard, MediaGrid, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media";
import {
  rankClip,
  searchClip,
  listClipByTags,
  listClipByActor,
  getClipDetail,
  incrementClipView,
  getClipUsedActors,
  type Clip,
} from "@/api/clip";
import { getClipUsedTags } from "@/api/tag";
import { clipDetailToMediaItem, type MediaItemBase } from "@/utils/mediaAdapter";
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

function clipToBaseMedia(c: Clip): BaseMediaInfo {
  return {
    id: c.id,
    cnName: c.title,
    jpName: c.title,
    imageURL: buildCoverUrl(c.coverUrl, "clip"),
    viewCount: c.viewCount ?? 0,
    favoriteCount: c.favoriteCount ?? 0,
  };
}

export default function ClipPage() {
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
  const [list, setList] = useState<Clip[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);

  const [searchKeyword, setSearchKeyword] = useState("");
  const [searchMode, setSearchMode] = useState(false);

  const [tags, setTags] = useState<Tag[]>([]);
  const [selectedTagId, setSelectedTagId] = useState<number | null>(null);
  const [tagMode, setTagMode] = useState(false);

  // 演员维度 (clip 独有): used-actors 下拉 + by-actor 精确筛
  const [actors, setActors] = useState<string[]>([]);
  const [selectedActor, setSelectedActor] = useState<string | null>(null);
  const [actorMode, setActorMode] = useState(false);

  const [selectedItem, setSelectedItem] = useState<MediaItemBase | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

  const loadMoreRef = useRef<HTMLDivElement>(null);
  // 分集 num→url 暂存 (多集), 播放时写入 playerStore
  const episodeUrlsRef = useRef<Map<number, string>>(new Map());

  const mergeAppend = (prev: Clip[], incoming: Clip[]) => {
    const ids = new Set(prev.map((x) => x.id));
    return [...prev, ...incoming.filter((x) => !ids.has(x.id))];
  };

  const filterMode = searchMode || tagMode || actorMode;

  // 加载在用标签 + 在用演员
  useEffect(() => {
    if (authLoading || !isAuthenticated || !hasAccess) return;
    getClipUsedTags()
      .then((res: any) => {
        const data = res?.data || res || [];
        setTags(Array.isArray(data) ? data : []);
      })
      .catch(console.error);
    getClipUsedActors()
      .then((res) => setActors(Array.isArray(res) ? res : []))
      .catch(console.error);
  }, [authLoading, isAuthenticated, hasAccess]);

  const loadData = useCallback(async (pageNum: number, sort: SortType, append = false) => {
    setIsLoading(true);
    try {
      const pageData = await rankClip({ order: sort as any, page: pageNum, pageSize: PAGE_SIZE });
      const items = pageData?.list ?? [];
      if (items.length > 0) {
        setList((prev) => (append ? mergeAppend(prev, items) : items));
      } else if (!append) {
        setList([]);
      }
      setHasMore(items.length === PAGE_SIZE);
    } catch (error) {
      console.error("Load clip list failed:", error);
    } finally {
      setIsLoading(false);
    }
  }, []);

  const loadSearchData = useCallback(async (keyword: string, pageNum: number, append = false) => {
    setIsLoading(true);
    try {
      const pageData = await searchClip({ keyword, page: pageNum, pageSize: PAGE_SIZE });
      const items = pageData?.list ?? [];
      setList((prev) => (append ? mergeAppend(prev, items) : items));
      setHasMore(items.length === PAGE_SIZE);
    } catch (error) {
      console.error("Search clip failed:", error);
    } finally {
      setIsLoading(false);
    }
  }, []);

  const loadTagData = useCallback(async (tagId: number, pageNum: number, append = false) => {
    setIsLoading(true);
    try {
      const pageData = await listClipByTags({ tagIds: [tagId], page: pageNum, pageSize: PAGE_SIZE });
      const items = pageData?.list ?? [];
      setList((prev) => (append ? mergeAppend(prev, items) : items));
      setHasMore(items.length === PAGE_SIZE);
    } catch (error) {
      console.error("Load clip by tag failed:", error);
    } finally {
      setIsLoading(false);
    }
  }, []);

  const loadActorData = useCallback(async (actor: string, pageNum: number, append = false) => {
    setIsLoading(true);
    try {
      const pageData = await listClipByActor({ actor, page: pageNum, pageSize: PAGE_SIZE });
      const items = pageData?.list ?? [];
      setList((prev) => (append ? mergeAppend(prev, items) : items));
      setHasMore(items.length === PAGE_SIZE);
    } catch (error) {
      console.error("Load clip by actor failed:", error);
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
    if (!filterMode) {
      loadData(1, sortBy);
    }
  }, [sortBy, loadData, filterMode, authLoading, isAuthenticated, hasAccess]);

  // 无限滚动 (浏览/排序)
  useEffect(() => {
    if (filterMode || list.length === 0) return;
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
  }, [hasMore, page, sortBy, filterMode, list.length, loadData, isLoading]);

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

  // 演员模式无限滚动
  useEffect(() => {
    if (!actorMode || !selectedActor || list.length === 0) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMore && !isLoading) {
          const next = page + 1;
          setPage(next);
          loadActorData(selectedActor, next, true);
        }
      },
      { threshold: 0.1 }
    );
    if (loadMoreRef.current) observer.observe(loadMoreRef.current);
    return () => observer.disconnect();
  }, [actorMode, selectedActor, hasMore, page, list.length, loadActorData, isLoading]);

  const resetToBrowse = useCallback(() => {
    setSearchMode(false);
    setTagMode(false);
    setActorMode(false);
    setSelectedTagId(null);
    setSelectedActor(null);
    setSearchKeyword("");
    setPage(1);
    loadData(1, sortBy, false);
  }, [sortBy, loadData]);

  const handleSortChange = useCallback((sort: SortType) => {
    setSortBy(sort);
    setPage(1);
    setSearchMode(false);
    setTagMode(false);
    setActorMode(false);
    setSelectedTagId(null);
    setSelectedActor(null);
    setSearchKeyword("");
  }, []);

  const handleSearch = useCallback(() => {
    if (!searchKeyword.trim()) return;
    setSearchMode(true);
    setTagMode(false);
    setActorMode(false);
    setSelectedTagId(null);
    setSelectedActor(null);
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
        resetToBrowse();
      } else {
        setTagMode(true);
        setSearchMode(false);
        setActorMode(false);
        setSelectedActor(null);
        setSearchKeyword("");
        setSelectedTagId(tagId);
        setPage(1);
        loadTagData(tagId, 1, false);
      }
    },
    [selectedTagId, resetToBrowse, loadTagData]
  );

  const handleActorClick = useCallback(
    (actor: string) => {
      if (selectedActor === actor) {
        resetToBrowse();
      } else {
        setActorMode(true);
        setSearchMode(false);
        setTagMode(false);
        setSelectedTagId(null);
        setSearchKeyword("");
        setSelectedActor(actor);
        setPage(1);
        loadActorData(actor, 1, false);
      }
    },
    [selectedActor, resetToBrowse, loadActorData]
  );

  // 详情: 一次带回 episodes(分集 URL) + tagIds
  const handleCardClick = useCallback(
    async (c: Clip) => {
      try {
        const detail = await getClipDetail({ id: c.id });
        const tagNames = (detail.tagIds ?? [])
          .map((id) => tags.find((tg) => tg.id === id))
          .map((tg) => (tg ? (locale === "zh" ? tg.nameCn : tg.nameJp) : undefined))
          .filter((n): n is string => !!n);
        episodeUrlsRef.current = new Map((detail.episodes ?? []).map((e) => [e.num, e.url]));
        const mediaItem = clipDetailToMediaItem(detail, tagNames);
        mediaItem.imageURL = buildCoverUrl(detail.clip.coverUrl, "clip");
        setSelectedItem(mediaItem);
        setIsDetailOpen(true);
      } catch (error) {
        console.error("Failed to fetch clip details:", error);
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
      incrementClipView({ id: item.id }).catch(() => {});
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
        <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-rose-400/90 to-pink-400/90 flex items-center justify-center">
          <Film className="w-6 h-6 text-white" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">{tNav("clip")}</h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {locale === "zh" ? "网络短剧" : "ネット動画"}
          </p>
        </div>
      </div>

      {/* Sort Bar */}
      {!filterMode && (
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

      <div className="flex gap-8">
        {/* Content */}
        <div className="flex-1">
          {filterMode && (
            <div className="flex items-center gap-4 mb-6">
              <button
                onClick={resetToBrowse}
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
                {actorMode && selectedActor && (
                  <>
                    {locale === "zh" ? "演员: " : "出演: "}
                    <span className="font-medium text-gray-800 dark:text-gray-200">{selectedActor}</span>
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
              <Film className="w-16 h-16 mx-auto text-gray-300 dark:text-gray-600 mb-4" />
              <p className="text-gray-500 dark:text-gray-400">{tCommon("noData")}</p>
            </div>
          ) : (
            <>
              <MediaGrid>
                {list.map((c) => (
                  <MediaCard key={c.id} item={clipToBaseMedia(c)} onClick={() => handleCardClick(c)} />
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
          <div className={`sticky top-24 space-y-4 ${!filterMode ? "mt-[52px]" : ""}`}>
            {/* Search */}
            <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
              <h3 className="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {locale === "zh" ? "搜索 (名字/演员)" : "検索 (名前/出演)"}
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
                  <button onClick={handleSearch} className="p-2 rounded-lg bg-rose-400/90 text-white hover:bg-rose-500">
                    <Search className="w-5 h-5" />
                  </button>
                )}
              </div>
            </div>

            {/* Actors (clip 独有) */}
            {actors.length > 0 && (
              <div className="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-4">
                <h3 className="flex items-center gap-1.5 text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                  <Users className="w-4 h-4" />
                  {locale === "zh" ? "演员" : "出演者"}
                </h3>
                <div className="flex flex-wrap gap-2 max-h-60 overflow-y-auto">
                  {actors.map((actor) => (
                    <button
                      key={actor}
                      onClick={() => handleActorClick(actor)}
                      className={`px-3 py-1.5 rounded-full text-xs font-medium transition-colors
                        ${
                          selectedActor === actor
                            ? "bg-rose-400/90 text-white"
                            : "bg-gray-100 dark:bg-gray-700 text-gray-600 dark:text-gray-400 hover:bg-rose-100/80 dark:hover:bg-rose-900/20 hover:text-rose-600 dark:hover:text-rose-400"
                        }`}
                    >
                      {actor}
                    </button>
                  ))}
                </div>
              </div>
            )}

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
          </div>
        </div>
      </div>

      <MediaDetailModal item={selectedItem} isOpen={isDetailOpen} onClose={handleCloseDetail} onPlay={handlePlay} />
    </div>
  );
}
