"use client";

/**
 * 行列表 (音声): 声纹 · 标题 · 作者 / 第几集 · 时长。two = 两栏 (单篇、作者的作品); groups = 同一系列连在一起时上面一行系列名;
 * studio = 副标题再带「出品方 · 第 N 季」(有就带; 音声分类页的单篇)。
 *
 * ⭐ 音声没有封面, 用海报网格只会是一排空白 —— 哪个类型用行列表由分区配置 (TypeSource.homeAs) 决定, 这里只管画。
 * ⭐ 顺序是后端给的, 这里只在系列变化处插一行标题, ⛔ 不重排。
 */
import Link from "next/link";
import { Fragment, useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard } from "@/api/v2/generated/model";
import { episodeText } from "@/components/voice/countParts";
import { BlockSkeleton, SectionEmpty, SectionFailure, useInfiniteCards, type LoadPage } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { VoiceArt } from "@/components/voice/VoiceArt";
import b from "./Browse.module.css";
import s from "./VoiceRows.module.css";

export function RowList({ items, current, two, groups, studio }: { items: MediaCard[] | null; current?: number; two?: boolean; groups?: boolean; studio?: boolean }) {
  const t = useTranslations("voice");
  const tw = useTranslations("work");
  if (!items) return <BlockSkeleton height={260} />;
  return (
    <ol className={cn(s.rows, two && s.two)}>
      {items.map((v, i) => {
        // 系列 = (出品方, 系列名): 出品方 (maker) 变了也算换组
        const prev = items[i - 1];
        const newGroup = groups && v.series && (v.series !== prev?.series || v.maker !== prev?.maker);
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
                  <p>
                    {[
                      v.author,
                      episodeText(t, v.episodeNo, v.episodeMeasureWord),
                      studio ? v.maker : null,
                      studio && v.seasonNo ? tw("count.seasonNumber", { n: v.seasonNo }) : null,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </p>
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

/** 无限滚动的行列表 (单篇 / 某位作者 / 某个系列) */
export function InfiniteRows({ loadPage, two, groups, studio }: { loadPage: LoadPage; two?: boolean; groups?: boolean; studio?: boolean }) {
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
  if (status === "loading" && items.length === 0) return <RowList items={null} two={two} />;
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty title={t("grid.empty")} />;
  return (
    <>
      <RowList items={items} two={two} groups={groups} studio={studio} />
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "failed" && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && <p className={b.note}>{t("grid.end")}</p>}
    </>
  );
}

function clock(sec?: number): string {
  if (!sec) return "";
  const m = Math.floor(sec / 60),
    x = sec % 60;
  return m >= 60 ? `${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")}:${String(x).padStart(2, "0")}` : `${m}:${String(x).padStart(2, "0")}`;
}
