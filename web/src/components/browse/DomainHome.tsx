"use client";

/**
 * 领域首页 —— 按类型分段, 每段恰好两行, "查看全部 ›"进单类网格。视频首页与私密首页共用。
 *
 * ⭐ 为什么分段而不是混排 (2026-09-30 用户裁定): 混排的"全部"被反馈"有点乱" ——
 *   数据多为批量导入, 同批次的不同类型交错出现, 卡片上又没有类型标记。
 * ⭐ 数据: 计数一次 /browse/library; 每段各打自己那一条端点, 各自成败, 前端不合并、不排序。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { getLibraryOverview } from "@/api/v2/generated/browse/browse";
import { SectionEmpty, SectionFailure, useMediaTypeLabel, useSection } from "@/components/desk";
import { TwoRowGrid } from "@/components/video/TwoRowGrid";
import type { Domain, TypeSource } from "./domain";

/** 每段取多少张: 够最宽屏的两行 (1600px 容器约 9 列 × 2) 再留点余量 */
const SECTION_FETCH = 24;

export function DomainHome({ domain, top }: { domain: Domain; top?: ReactNode }) {
  const counts = useSection(async () => {
    const overview = await getLibraryOverview();
    return new Map((overview?.sections ?? []).map((s) => [s.mediaType, s.count]));
  });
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
  const typeLabel = useMediaTypeLabel();
  const { state, reload } = useSection(async () => (await src.latest({ limit: SECTION_FETCH }))?.items ?? []);

  return (
    <section className="flex flex-col gap-4">
      <header className="flex items-baseline gap-2">
        <h2 className="font-serif text-section font-extrabold text-ink">{typeLabel(src.mediaType)}</h2>
        {count !== undefined && <span className="font-mono text-numeric text-faint">{count}</span>}
        <span className="flex-1" />
        <Link href={domain.browseHref(src.mediaType)} className="text-more text-accent-text hover:underline">
          {t("viewAll")}
        </Link>
      </header>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : state.status === "loaded" && state.data.length === 0 ? (
        <SectionEmpty>{t("grid.empty")}</SectionEmpty>
      ) : (
        <TwoRowGrid items={state.status === "loaded" ? state.data : null} skeletonType={src.mediaType} />
      )}
    </section>
  );
}
