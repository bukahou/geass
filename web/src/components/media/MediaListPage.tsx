"use client";

/**
 * ========================================
 * 通用媒体列表页 (≈ iOS MediaListScreen + MediaGridView)
 * ========================================
 * 6 个视频资源页的共性骨架: Hero轮播 → 搜索/排序 → 筛选胶囊 → 网格 → 无限滚动 → 详情弹窗 → 播放。
 * 差异全部来自 MediaResourceConfig (取数/详情映射/筛选维度/卡片布局)。
 * 页面文件只剩 <MediaListPage config={mediaResources.xxx} /> 一行。
 */
import { useState, useEffect, useCallback, useRef, useMemo } from "react";
import { useRouter } from "next/navigation";
import { Search, X } from "lucide-react";
import { useLocale } from "next-intl";
import { MediaCard, MediaGrid, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media/MediaDetailModal";
import { HeroBanner } from "./HeroBanner";
import { FilterChips, type ChipOption } from "./FilterChips";
import { useMediaDetailPlayback } from "@/hooks/useMediaDetailPlayback";
import { useAuthStore, useHasPermission } from "@/store/authStore";
import type { MediaResourceConfig, MediaListQuery } from "@/config/mediaResourceTypes";
import type { Tag, BaseMediaInfo } from "@/types/media";
import type { MediaItemBase } from "@/utils/mediaAdapter";

const PAGE_SIZE = 24;

const emptyQuery = (): MediaListQuery => ({ sort: "release", keyword: "", tagId: null, extra: {} });

export function MediaListPage({ config }: { config: MediaResourceConfig }) {
  const router = useRouter();
  const locale = useLocale();
  const zh = locale === "zh";

  // ===== 权限门禁 (受限资源需对应权限; 公开资源不拦) =====
  //
  // ⚠️ 这是【渲染判断】—— 决定要不要把用户弹回首页, 避免他停在一个
  // 全是 403 的壳上。⛔ 它不是安全边界: 真正的门禁在网关,
  // 绕过这里不会多拿到任何数据。
  const { isAuthenticated, isLoading: authLoading } = useAuthStore();
  const needsGate = config.requiredPermission !== null;
  const hasPerm = useHasPermission(config.requiredPermission ?? "");
  const blocked = needsGate && (!isAuthenticated || !hasPerm);

  useEffect(() => {
    if (needsGate && !authLoading && blocked) router.push("/");
  }, [needsGate, authLoading, blocked, router]);

  // ===== 查询状态 (单一对象; 变更即重置列表) =====
  const [query, setQuery] = useState<MediaListQuery>(emptyQuery);
  const [keywordInput, setKeywordInput] = useState("");
  const queryRef = useRef(query);
  queryRef.current = query;

  // ===== 列表数据 =====
  const [list, setList] = useState<BaseMediaInfo[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const pageRef = useRef(1);
  const hasMoreRef = useRef(true);
  const loadingRef = useRef(false);
  const sentinelRef = useRef<HTMLDivElement>(null);

  // ===== 筛选选项 (在用标签 + 资源特有维度) =====
  const [tags, setTags] = useState<Tag[]>([]);
  const [extraOptions, setExtraOptions] = useState<Record<string, string[]>>({});

  // ===== 详情弹窗 + 播放 (共享 hook: 详情解析/续播 startTime 同首页/搜索页语义) =====
  const detail = useMediaDetailPlayback();

  // ===== 数据加载 =====

  const load = useCallback(
    async (pageNum: number, append: boolean) => {
      if (loadingRef.current) return;
      loadingRef.current = true;
      setIsLoading(true);
      try {
        const items = await config.fetchPage(queryRef.current, pageNum, PAGE_SIZE);
        setList((prev) => {
          if (!append) return items;
          const seen = new Set(prev.map((x) => x.id));
          return [...prev, ...items.filter((x) => !seen.has(x.id))];
        });
        hasMoreRef.current = items.length === PAGE_SIZE;
        pageRef.current = pageNum;
      } catch (error) {
        console.error(`Load ${config.key} list failed:`, error);
        if (!append) setList([]);
      } finally {
        loadingRef.current = false;
        setIsLoading(false);
      }
    },
    [config]
  );

  // 查询变更 → 重置加载第一页
  useEffect(() => {
    if (blocked || authLoading) return;
    hasMoreRef.current = true;
    void load(1, false);
  }, [query, load, blocked, authLoading]);

  // 筛选选项加载 (一次)
  useEffect(() => {
    if (blocked || authLoading) return;
    config.fetchUsedTags().then(setTags).catch(console.error);
    for (const f of config.extraFilters) {
      f.loadOptions()
        .then((opts) => setExtraOptions((prev) => ({ ...prev, [f.key]: opts })))
        .catch(console.error);
    }
  }, [config, blocked, authLoading]);

  // 无限滚动
  useEffect(() => {
    const el = sentinelRef.current;
    if (!el) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasMoreRef.current && !loadingRef.current) {
          void load(pageRef.current + 1, true);
        }
      },
      { rootMargin: "400px" }
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [load, list.length]);

  // ===== 交互 =====

  const submitKeyword = useCallback(() => {
    setQuery((q) => ({ ...q, keyword: keywordInput.trim() }));
  }, [keywordInput]);

  const clearKeyword = useCallback(() => {
    setKeywordInput("");
    setQuery((q) => ({ ...q, keyword: "" }));
  }, []);

  const tagNamesResolver = useCallback(
    (ids: number[]) =>
      ids
        .map((id) => tags.find((t) => t.id === id))
        .map((t) => (t ? (zh ? t.nameCn : t.nameJp || t.nameCn) : undefined))
        .filter((n): n is string => !!n),
    [tags, zh]
  );

  const handleCardClick = useCallback(
    (item: BaseMediaInfo) => void detail.openDetail(config, item.id, tagNamesResolver),
    [config, tagNamesResolver, detail]
  );

  // ===== 筛选胶囊数据 =====

  const tagChips: ChipOption[] = useMemo(
    () => tags.map((t) => ({ value: String(t.id), label: zh ? t.nameCn : t.nameJp || t.nameCn })),
    [tags, zh]
  );

  // ===== 渲染 =====

  if (needsGate && (authLoading || blocked)) {
    return (
      <div className="flex justify-center items-center min-h-[60vh]">
        <LoadingSpinner size="lg" />
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-neutral-950 text-white">
      <HeroBanner images={config.bannerImages} title={zh ? config.titleZh : config.titleJa} />

      <div className="max-w-7xl mx-auto px-4 pb-12 relative">
        {/* 搜索 + 排序行 */}
        <div className="flex flex-wrap items-center gap-3 py-4">
          <div className="flex items-center gap-2 flex-1 min-w-56 max-w-sm h-9 px-3 rounded-full bg-white/5 border border-white/15 focus-within:border-violet-400/70 transition-colors">
            <Search className="w-4 h-4 text-neutral-500 shrink-0" />
            <input
              type="text"
              value={keywordInput}
              onChange={(e) => setKeywordInput(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && submitKeyword()}
              placeholder={zh ? "搜索..." : "検索..."}
              className="flex-1 bg-transparent text-sm text-white placeholder-neutral-500 focus:outline-none"
            />
            {(keywordInput || query.keyword) && (
              <button onClick={clearKeyword} aria-label="clear">
                <X className="w-4 h-4 text-neutral-500 hover:text-white" />
              </button>
            )}
          </div>

          <div className="flex gap-2">
            {config.sortOptions.map((opt) => (
              <button
                key={opt.key}
                onClick={() => setQuery((q) => ({ ...q, sort: opt.key }))}
                className={`px-3.5 h-9 lg:h-8 rounded-full text-sm border transition-all ${
                  query.sort === opt.key
                    ? "bg-violet-600/35 border-violet-500 text-white"
                    : "border-white/20 text-white/75 hover:border-violet-400/60"
                }`}
              >
                {zh ? opt.labelZh : opt.labelJa}
              </button>
            ))}
          </div>
        </div>

        {/* 筛选胶囊: 标签行 + 资源特有维度行 */}
        <div className="space-y-2 pb-4">
          <FilterChips
            title={zh ? "标签" : "タグ"}
            options={tagChips}
            selected={query.tagId ? String(query.tagId) : null}
            onSelect={(v) => setQuery((q) => ({ ...q, tagId: v ? Number(v) : null }))}
            allLabel={zh ? "全部" : "すべて"}
          />
          {config.extraFilters.map((f) => (
            <FilterChips
              key={f.key}
              title={zh ? f.labelZh : f.labelJa}
              options={(extraOptions[f.key] ?? []).map((o) => ({ value: o, label: o }))}
              selected={query.extra[f.key] ?? null}
              onSelect={(v) => setQuery((q) => ({ ...q, extra: { ...q.extra, [f.key]: v } }))}
              allLabel={zh ? "全部" : "すべて"}
            />
          ))}
        </div>

        {/* 网格 */}
        {isLoading && list.length === 0 ? (
          <div className="flex justify-center py-20">
            <LoadingSpinner size="lg" />
          </div>
        ) : list.length === 0 ? (
          <p className="text-center py-20 text-neutral-500">
            {zh ? "暂无内容" : "コンテンツがありません"}
          </p>
        ) : (
          <>
            <MediaGrid layout={config.cardLayout}>
              {list.map((item) => (
                <MediaCard
                  key={item.id}
                  item={item}
                  layout={config.cardLayout}
                  onClick={() => handleCardClick(item)}
                />
              ))}
            </MediaGrid>
            {hasMoreRef.current && (
              <div ref={sentinelRef} className="flex justify-center py-8">
                {isLoading && <LoadingSpinner size="md" />}
              </div>
            )}
          </>
        )}
      </div>

      <MediaDetailModal
        item={detail.selectedItem}
        isOpen={detail.isDetailOpen}
        onClose={detail.closeDetail}
        onPlay={detail.handlePlay}
      />
    </div>
  );
}
