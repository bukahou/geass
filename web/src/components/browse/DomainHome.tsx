"use client";

/**
 * 领域首页 —— 按类型分段, 每段恰好两行, "查看全部 ›"进单类网格。视频首页与私密首页共用。
 *
 * ⭐ 为什么分段而不是混排 (2026-09-30 用户裁定): 混排的"全部"被反馈"有点乱" ——
 *   数据多为批量导入, 同批次的不同类型交错出现, 卡片上又没有类型标记。
 * ⭐ 数据: 计数一次 /browse/library; 每段各打自己那一条端点, 各自成败, 前端不合并、不排序。
 */
import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Play, RefreshCw } from "lucide-react";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { workHref } from "@/components/shell/routes";
import { useSwapStore } from "@/store/swapStore";
import { useTranslations } from "next-intl";
import { getLibraryOverview } from "@/api/v2/generated/browse/browse";
import { SectionEmpty, SectionFailure, useMediaTypeLabel, useSection } from "@/components/desk";
import { TwoRowGrid } from "@/components/video/TwoRowGrid";
import type { Domain, TypeSource } from "./domain";

/** 每段取多少张: 够最宽屏的两行 (约 9 列 × 2) 再给「换一换」留两屏余量 */
const SECTION_FETCH = 48;

export function DomainHome({ domain, top }: { domain: Domain; top?: ReactNode }) {
  const counts = useSection(async () => {
    const overview = await getLibraryOverview();
    return new Map((overview?.sections ?? []).map((s) => [s.mediaType, s.count]));
  });
  // 登记右下角的「换一换」浮动按钮 (外壳不认识页面, 由页面自己说"我支持"; 卸载时撤销)
  const registerSwap = useSwapStore((s) => s.register);
  useEffect(() => registerSwap(), [registerSwap]);
  const countOf = (src: TypeSource) =>
    counts.state.status === "loaded" ? counts.state.data.get(src.mediaType) : undefined;

  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-10 px-4 py-6 min-[900px]:px-8">
      {top}
      {domain.types.map((src) => (
        <TypeSection key={src.mediaType} domain={domain} src={src} count={countOf(src)} />
      ))}
    </div>
  );
}

function TypeSection({ domain, src, count }: { domain: Domain; src: TypeSource; count?: number }) {
  const t = useTranslations("browse");
  const h = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const { state, reload } = useSection(async () => {
    const [page, tags] = await Promise.all([
      src.latest({ limit: SECTION_FETCH }),
      src.homeAs === "rows" ? Promise.resolve([]) : src.tags({ limit: 6 }).catch(() => []),
    ]);
    return { items: page?.items ?? [], tags };
  });
  // ⭐ 换一换: 在已取到的列表里往后翻一屏 (列数 × 2), 不发新请求; 头部按钮与右下浮动按钮都触发它
  const [offset, setOffset] = useState(0);
  const cols = useRef(6);
  const onColumns = useCallback((c: number) => (cols.current = c), []);
  const items = state.status === "loaded" ? state.data.items : null;
  const swap = useCallback(() => {
    if (!items?.length) return;
    setOffset((o) => (o + cols.current * 2) % items.length);
  }, [items]);
  useEffect(() => {
    window.addEventListener("geass:swap", swap);
    return () => window.removeEventListener("geass:swap", swap);
  }, [swap]);
  const shown = items ? [...items.slice(offset), ...items.slice(0, offset)] : null;

  return (
    <section className="flex flex-col gap-4">
      <header className="zone-head">
        <span className="zone-ic" style={{ background: ZONE_COLOR[src.mediaType] ?? "var(--accent)" }}>
          <Play className="size-3.5 fill-current" />
        </span>
        <h2 className="font-serif text-section font-extrabold text-ink">{typeLabel(src.mediaType)}</h2>
        {count !== undefined && <span className="font-mono text-numeric text-faint">{count}</span>}
        {state.status === "loaded" && state.data.tags.length > 0 && (
          <span className="zone-tags">
            {state.data.tags.map((g) => (
              <Link key={g.id} href={domain.browseHref(src.mediaType, { tag: g.id })}>
                {g.name}
              </Link>
            ))}
          </span>
        )}
        <span className="flex-1" />
        {src.homeAs !== "rows" && (
          <button type="button" className="zone-tool" onClick={swap}>
            <RefreshCw className="size-3.5" />
            {h("swap")}
          </button>
        )}
        <Link href={domain.browseHref(src.mediaType)} className="zone-tool">
          {h("more")}
        </Link>
      </header>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : state.status === "loaded" && state.data.items.length === 0 ? (
        <SectionEmpty>{t("grid.empty")}</SectionEmpty>
      ) : src.homeAs === "rows" ? (
        <RowList items={shown?.slice(0, 8) ?? null} />
      ) : (
        <TwoRowGrid items={shown} skeletonType={src.mediaType} onColumns={onColumns} />
      )}
    </section>
  );
}

/** 行列表 (音声): 集号 · 标题 · 系列 / 作者 · 时长 */
function RowList({ items }: { items: MediaCard[] | null }) {
  if (!items) return <div className="skeleton h-40 rounded-card" />;
  return (
    <div className="lift rounded-card border-[0.5px] border-line bg-raised p-2">
      {items.map((v, i) => (
        <Link key={v.mediaId} href={workHref(v.mediaType, v.mediaId)} className="flex items-center gap-3 rounded-panel px-3 py-2.5 hover:bg-sunken">
          <span className="w-6 text-right font-mono text-numeric text-faint">{v.episodeNo ?? i + 1}</span>
          <span className="flex min-w-0 flex-1 flex-col gap-0.5">
            <span className="truncate text-row-title text-ink">{v.title}</span>
            <span className="truncate text-card-sub text-faint">{[v.series, v.author].filter(Boolean).join(" · ")}</span>
          </span>
          <span className="font-mono text-numeric text-faint">{formatDuration(v.durationSeconds)}</span>
        </Link>
      ))}
    </div>
  );
}

function formatDuration(s?: number): string {
  if (!s) return "";
  const m = Math.floor(s / 60), x = s % 60;
  return m >= 60 ? `${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")}:${String(x).padStart(2, "0")}` : `${m}:${String(x).padStart(2, "0")}`;
}

/** 分区图标的颜色 (只是区分, 不表达状态) */
const ZONE_COLOR: Partial<Record<MediaType, string>> = {
  anime: "#a3690f", drama: "#3d6b8a", movie: "#7a4a3a",
  av: "#7d4f86", uraanime: "#8a5a6b", threed: "#5a6b8a", clip: "#6b5a8a", voice: "#4f6f66",
};
