"use client";

/**
 * 行列表 (音声): 集号 · 标题 · 系列 / 作者 · 时长。
 *
 * ⭐ 音声没有封面, 用海报网格只会是一排空白占位 —— 设计稿在首页、货架、全部作品里都用行列表。
 *   哪个类型用行列表由分区配置 (TypeSource.homeAs) 决定, 这里只管画。
 */
import Link from "next/link";
import { useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard } from "@/api/v2/generated/model";
import { SectionEmpty, SectionFailure, useInfiniteCards, type LoadPage } from "@/components/desk";
import { workHref } from "@/components/shell/routes";

export function RowList({ items, numbered = true }: { items: MediaCard[] | null; numbered?: boolean }) {
  if (!items) return <div className="skeleton h-40 rounded-card" />;
  return (
    <div className="lift rounded-card border-[0.5px] border-line bg-raised p-2">
      {items.map((v, i) => (
        <Link key={v.mediaId} href={workHref(v.mediaType, v.mediaId)} className="flex items-center gap-3 rounded-panel px-3 py-2.5 hover:bg-sunken">
          {numbered && <span className="w-6 text-right font-mono text-numeric text-faint">{v.episodeNo ?? i + 1}</span>}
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

/** 无限滚动的行列表 (某个标签 / 全部作品) */
export function InfiniteRows({ loadPage }: { loadPage: LoadPage }) {
  const t = useTranslations("browse");
  const { items, status, fetchNext } = useInfiniteCards(loadPage);
  const sentinel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "800px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);
  if (status === "loading" && items.length === 0) return <RowList items={null} />;
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty>{t("grid.empty")}</SectionEmpty>;
  return (
    <>
      <RowList items={items} />
      <div ref={sentinel} aria-hidden className="h-px" />
      {status === "failed" && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && <p className="py-4 text-center text-caption text-faint">{t("grid.end")}</p>}
    </>
  );
}

function formatDuration(s?: number): string {
  if (!s) return "";
  const m = Math.floor(s / 60), x = s % 60;
  return m >= 60 ? `${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")}:${String(x).padStart(2, "0")}` : `${m}:${String(x).padStart(2, "0")}`;
}
