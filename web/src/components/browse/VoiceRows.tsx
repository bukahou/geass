"use client";

/**
 * 行列表 (音声): 主视觉 · 标题 · 作者 / 第几集 · 时长; 同一系列连在一起时上面一行系列名。
 *
 * ⭐ 音声没有封面, 用海报网格只会是一排空白 —— 哪个类型用行列表由分区配置 (TypeSource.homeAs) 决定, 这里只管画。
 * ⭐ 顺序是后端给的 (系列聚合 + 组内集号正序), 这里只在系列变化处插一行标题, ⛔ 不重排。
 */
import Link from "next/link";
import { Fragment, useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard } from "@/api/v2/generated/model";
import { BlockSkeleton, SectionEmpty, SectionFailure, useInfiniteCards, type LoadPage } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { VoiceArt } from "@/components/voice/VoiceArt";
import s from "./Browse.module.css";

export function RowList({ items, current }: { items: MediaCard[] | null; current?: number }) {
  const t = useTranslations("voice");
  if (!items) return <BlockSkeleton height={260} />;
  return (
    <ol className={s.rows}>
      {items.map((v, i) => {
        const newGroup = v.series && v.series !== items[i - 1]?.series;
        return (
          <Fragment key={v.mediaId}>
            {newGroup && <li className={s.grp}>{v.series}</li>}
            <li>
              <Link href={workHref(v.mediaType, v.mediaId)} className={cn(v.mediaId === current && s.on)} aria-current={v.mediaId === current ? "true" : undefined}>
                <span className={s.art}>
                  <VoiceArt id={v.mediaId} />
                </span>
                <span style={{ minWidth: 0 }}>
                  <h4>{v.title}</h4>
                  <p>{[v.author, v.episodeNo ? t("episodeNo", { n: v.episodeNo }) : null].filter(Boolean).join(" · ")}</p>
                </span>
                <span className={s.du}>{clock(v.durationSeconds)}</span>
              </Link>
            </li>
          </Fragment>
        );
      })}
    </ol>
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
  if (status === "done" && items.length === 0) return <SectionEmpty title={t("grid.empty")} />;
  return (
    <>
      <RowList items={items} />
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "failed" && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && <p className={s.note}>{t("grid.end")}</p>}
    </>
  );
}

function clock(sec?: number): string {
  if (!sec) return "";
  const m = Math.floor(sec / 60),
    x = sec % 60;
  return m >= 60 ? `${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")}:${String(x).padStart(2, "0")}` : `${m}:${String(x).padStart(2, "0")}`;
}
