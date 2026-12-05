"use client";

/**
 * 「各年份作品数」的叠柱图 —— 公开首页与私密首页的片库一条共用, ⭐ 只负责画。
 *
 * ⭐ 数与分柱全由后端给好 (/browse/library 的 publicYears / privateYears: 哪几类、从哪一年画起、更早的并成一柱、补空年份、叠的顺序)。
 *   这里只做: 柱高 = 这一柱合计 / 最高那柱的合计; 每柱按 counts 的顺序自下而上叠; 横轴每 5 年标一次。
 *   ⛔ 不在前端补年份、合并年份、挑类型或写死「从哪一年起」。
 * ⭐ 外观由调用方给 (公开 / 私密两边的配色与间距不同): look 是各自 CSS module 里的类名, tones[k] 是 counts 第 k 项的颜色。
 */
import { useTranslations } from "next-intl";
import type { YearChart } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";

export interface YearBarsLook {
  /** 整块 (柱 + 图例) */
  box?: string;
  /** 柱子那一排 */
  bars: string;
  /** 每柱里叠起来的那一段 (可省略, 由 bars 的后代选择器给样式) */
  stack?: string;
  /** 图例那一行 */
  legend: string;
  /** counts 第 k 项 (= mediaTypes 第 k 个) 的颜色, 柱子与图例共用 */
  tones: string[];
}

export function YearBars({ chart, look }: { chart: YearChart; look: YearBarsLook }) {
  const t = useTranslations("yearBars");
  const typeLabel = useMediaTypeLabel();
  const max = Math.max(1, ...chart.columns.map((c) => c.total));
  return (
    <div className={look.box}>
      <div className={look.bars} role="img" aria-label={t("label")}>
        {chart.columns.map((c) => {
          const when = c.earlier ? t("earlier") : t("yearN", { y: c.year });
          const detail = c.counts.map((x) => t("part", { kind: typeLabel(x.mediaType), n: x.count })).join(t("sep"));
          return (
            <div key={c.earlier ? "earlier" : c.year} title={t("tip", { when, detail })}>
              <span className={look.stack} style={{ height: `${((c.total / max) * 100).toFixed(1)}%` }}>
                {c.counts.map((x, k) => (x.count ? <i key={x.mediaType} className={look.tones[k]} style={{ flex: x.count }} /> : null)).reverse()}
              </span>
              <small>{c.earlier ? t("earlyShort") : c.year % 5 === 0 ? String(c.year).slice(2) : ""}</small>
            </div>
          );
        })}
      </div>
      <div className={look.legend}>
        {chart.mediaTypes.map((mt, k) => (
          <span key={mt}>
            <i className={look.tones[k]} />
            {typeLabel(mt)}
          </span>
        ))}
        <em>{chart.since !== undefined ? t("sinceNote", { year: chart.since }) : t("byYear")}</em>
      </div>
    </div>
  );
}
