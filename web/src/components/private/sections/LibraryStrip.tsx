"use client";

/**
 * 首页最下面的片库一条: 各类的数量 + 各年份作品数的柱图 —— 都来自同一次 /browse/library。
 * ⭐ 柱图的数后端已叠好 (privateYears: 年份连续、每年各类按固定顺序、带合计), 这里只画: 柱高 = 这一年合计 / 最高那年的合计。
 *   ⛔ 前端不拿列表自己数, 也不自己补空年份、不按年份合并几类。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MediaType, YearStack } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { privateDomain } from "@/components/browse/domains";
import { useLibraryCounts, usePrivateYears } from "@/components/shell/useLibraryCounts";
import s from "./Sections.module.css";

/** 柱子从下往上的颜色 (按每年 counts 的位置, 后端的顺序固定) */
const TONES = [s.y0, s.y1, s.y2];

export function LibraryStrip() {
  const t = useTranslations("private.library");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const years = usePrivateYears();
  return (
    <section className={s.lib}>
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
      {years && years.length > 0 && <YearBars years={years} label={typeLabel} />}
    </section>
  );
}

function YearBars({ years, label }: { years: YearStack[]; label: (mt: MediaType) => string }) {
  const t = useTranslations("private.library");
  const max = Math.max(1, ...years.map((y) => y.total));
  const legend = years[0].counts.map((c) => c.mediaType);
  return (
    <div className={s.libH}>
      <div className={s.bars}>
        {years.map(({ year, total, counts }) => (
          <div key={year} title={t("yearTip", { year, detail: counts.map((c) => `${label(c.mediaType)} ${c.count}`).join(" · ") })}>
            <span style={{ height: `${((total / max) * 100).toFixed(1)}%` }}>
              {counts.map((c, k) => (c.count ? <i key={c.mediaType} className={TONES[k]} style={{ flex: c.count }} /> : null)).reverse()}
            </span>
            <small>{year % 5 === 0 ? String(year).slice(2) : ""}</small>
          </div>
        ))}
      </div>
      <div className={s.legend}>
        {legend.map((mt, k) => (
          <span key={mt}>
            <i className={TONES[k]} />
            {label(mt)}
          </span>
        ))}
        <em>{t("byYear")}</em>
      </div>
    </div>
  );
}
