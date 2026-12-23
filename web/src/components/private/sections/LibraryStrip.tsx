"use client";

/**
 * 首页最下面的片库一条: 各类的数量 + 各年份作品数的柱图 —— 都来自同一次 /browse/library。
 * ⭐ 柱图由后端分好柱、叠好 (privateYears), 画法与公开首页共用 YearBars, 这里只给私密这边的配色。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { MissingNote, useMediaTypeLabel } from "@/components/desk";
import { privateDomain } from "@/components/browse/domains";
import { YearBars } from "@/components/browse/YearBars";
import { useLibraryCounts, useLibraryMissing, useYearChart } from "@/components/shell/useLibraryCounts";
import s from "./Sections.module.css";

/** 柱子从下往上的颜色 (按每年 counts 的位置, 后端的顺序固定) */
const LOOK = { box: s.libH, bars: s.bars, legend: s.legend, tones: [s.y0, s.y1, s.y2] };

export function LibraryStrip() {
  const t = useTranslations("private.library");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const years = useYearChart("private");
  const { missing, refill } = useLibraryMissing(privateDomain.types.map((x) => x.mediaType));
  return (
    <section className={s.lib}>
      <MissingNote parts={missing} onRetry={refill} className={s.libMissing} />
      <div className={s.libN}>
        {privateDomain.types.map((x) => {
          const n = counts?.get(x.mediaType);
          return (
            <Link key={x.mediaType} href={privateDomain.browseHref(x.mediaType)}>
              <b>{n ?? "–"}</b>
              <span>{t(x.homeAs === "rows" ? "episodesOf" : "worksOf", { kind: typeLabel(x.mediaType) })}</span>
            </Link>
          );
        })}
      </div>
      {years && <YearBars chart={years} look={LOOK} />}
    </section>
  );
}
