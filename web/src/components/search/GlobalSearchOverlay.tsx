"use client";

/**
 * 全局搜索覆盖层 (≈ iOS SearchTabView 的 web 形态)。
 * 独立 /search 页已下线, 搜索改为全局覆盖层: 桌面顶栏回车 / 移动底部 tab「检索」打开。
 * 关键词防抖即搜 → 六类资源并发 (成人类按 role 过滤) → 类型胶囊切换 → 卡片网格 → 详情弹窗。
 */
import { useState, useEffect, useCallback, useRef } from "react";
import { Search, X, ArrowLeft } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { useHasPermission } from "@/store/authStore";
import { useSearchOverlayStore } from "@/store/searchOverlayStore";
import { searchAll, type UnifiedSearchResponse } from "@/api/search";
import { MediaCard, LoadingSpinner } from "@/components/ui";
import { MediaDetailModal } from "@/components/media/MediaDetailModal";
import { useMediaDetailPlayback } from "@/hooks/useMediaDetailPlayback";
import { mediaResources } from "@/config/mediaResources";
import { toSearchSections, ADULT_SECTIONS, type SearchSectionKey } from "./searchResultAdapter";

const DEBOUNCE_MS = 450;

export function GlobalSearchOverlay() {
  const { isOpen, initialKeyword, closeSearch } = useSearchOverlayStore();
  const t = useTranslations("search");
  const tNav = useTranslations("nav");
  const hasAdultAccess = useHasPermission("content:adult");

  const [keyword, setKeyword] = useState("");
  const [response, setResponse] = useState<UnifiedSearchResponse | null>(null);
  const [activeType, setActiveType] = useState<SearchSectionKey | "all">("all");
  const [isLoading, setIsLoading] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  const detail = useMediaDetailPlayback();

  // 打开时: 预填关键词 + 聚焦 + 锁背景滚动
  useEffect(() => {
    if (!isOpen) return;
    setKeyword(initialKeyword);
    setActiveType("all");
    if (!initialKeyword) setResponse(null);
    const focusTimer = setTimeout(() => inputRef.current?.focus(), 50);
    document.body.style.overflow = "hidden";
    return () => {
      clearTimeout(focusTimer);
      document.body.style.overflow = "";
    };
  }, [isOpen, initialKeyword]);

  // ESC 关闭
  useEffect(() => {
    if (!isOpen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && closeSearch();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [isOpen, closeSearch]);

  // 防抖即搜
  useEffect(() => {
    if (!isOpen) return;
    const q = keyword.trim();
    if (!q) {
      setResponse(null);
      return;
    }
    const timer = setTimeout(async () => {
      setIsLoading(true);
      try {
        setResponse(await searchAll(q, hasAdultAccess, 1, 20));
      } catch (error) {
        console.error("统一搜索失败:", error);
        setResponse(null);
      } finally {
        setIsLoading(false);
      }
    }, DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [keyword, isOpen, hasAdultAccess]);

  const sections = response
    ? toSearchSections(response).filter(
        (s) => (hasAdultAccess || !ADULT_SECTIONS.has(s.type)) && (activeType === "all" || s.type === activeType)
      )
    : [];
  const allSections = response
    ? toSearchSections(response).filter((s) => hasAdultAccess || !ADULT_SECTIONS.has(s.type))
    : [];
  const total = allSections.reduce((n, s) => n + s.items.length, 0);

  const typeLabel = useCallback(
    (type: SearchSectionKey): string => {
      const key = type === "uraAnime" ? "uraAnime" : type;
      return tNav(key === "av" ? "video" : key);
    },
    [tNav]
  );

  const handleCardClick = useCallback(
    (type: SearchSectionKey, id: number) => {
      const config = mediaResources[type];
      if (config) void detail.openDetail(config, id);
    },
    [detail]
  );

  if (!isOpen) return null;

  return (
    <div className="fixed inset-0 z-[80] bg-neutral-950/98 backdrop-blur-sm flex flex-col">
      {/* 搜索头 (safe-area 顶部让位) */}
      <div className="shrink-0 pt-[env(safe-area-inset-top)]">
        <div className="flex items-center gap-3 h-16 px-4 max-w-4xl mx-auto w-full">
          <button onClick={closeSearch} aria-label="back" className="lg:hidden p-2 -ml-2 text-white/80">
            <ArrowLeft className="w-5 h-5" />
          </button>
          <div className="flex-1 flex items-center gap-2 h-11 px-4 rounded-full bg-white/10 border border-white/15 focus-within:border-violet-400/70 transition-colors">
            <Search className="w-4 h-4 text-neutral-500 shrink-0" />
            <input
              ref={inputRef}
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder={t("enterKeyword")}
              className="flex-1 bg-transparent text-base sm:text-sm text-white placeholder-neutral-500 focus:outline-none"
            />
            {keyword && (
              <button onClick={() => setKeyword("")} aria-label="clear">
                <X className="w-4 h-4 text-neutral-500" />
              </button>
            )}
          </div>
          <button onClick={closeSearch} className="hidden lg:block p-2 text-white/60 hover:text-white" aria-label="close">
            <X className="w-6 h-6" />
          </button>
        </div>

        {/* 类型胶囊 (有结果才显示) */}
        {total > 0 && (
          <div className="flex gap-2 px-4 pb-3 max-w-4xl mx-auto w-full overflow-x-auto scrollbar-none">
            <TypeChip label={`${t("all")} (${total})`} active={activeType === "all"} onClick={() => setActiveType("all")} />
            {allSections.map((s) => (
              <TypeChip
                key={s.type}
                label={`${typeLabel(s.type)} (${s.items.length})`}
                active={activeType === s.type}
                onClick={() => setActiveType(s.type)}
              />
            ))}
          </div>
        )}
      </div>

      {/* 结果区 (内滚) */}
      <div className="flex-1 overflow-y-auto px-4 pb-[calc(2rem+env(safe-area-inset-bottom))]">
        <div className="max-w-4xl mx-auto">
          {isLoading ? (
            <div className="flex justify-center py-16">
              <LoadingSpinner size="lg" />
            </div>
          ) : !keyword.trim() ? (
            <EmptyHint text={t("enterKeyword")} />
          ) : response && total === 0 ? (
            <EmptyHint text={t("noResults")} />
          ) : (
            <div className="space-y-8 pt-2">
              {sections.map((section) => (
                <div key={section.type}>
                  {activeType === "all" && (
                    <h2 className="text-base font-semibold text-white/85 mb-3">{typeLabel(section.type)}</h2>
                  )}
                  <div className="grid grid-cols-3 sm:grid-cols-4 lg:grid-cols-5 gap-3">
                    {section.items.map((item) => (
                      <MediaCard
                        key={`${section.type}-${item.id}`}
                        item={item}
                        layout={mediaResources[section.type].cardLayout}
                        onClick={() => handleCardClick(section.type, item.id)}
                      />
                    ))}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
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

function TypeChip({ label, active, onClick }: { label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className={`shrink-0 px-3.5 h-9 rounded-full text-sm border transition-all ${
        active
          ? "bg-violet-600/35 border-violet-500 text-white"
          : "border-white/20 text-white/75 hover:border-violet-400/60"
      }`}
    >
      {label}
    </button>
  );
}

function EmptyHint({ text }: { text: string }) {
  return (
    <div className="text-center py-20">
      <Search className="w-14 h-14 mx-auto text-neutral-700 mb-4" />
      <p className="text-neutral-500">{text}</p>
    </div>
  );
}
