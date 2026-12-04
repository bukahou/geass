"use client";

/**
 * 首页最下面的片库一条: 各类的数量 (与左边栏同一次 /browse/library) + 各年份作品数的柱图。
 * ⭐ 年份的数都是后端算的 (/browse/{type}/years, 只给发布日靠得住的类型 = 配了「最新发布」的那几类);
 *   这里只把几类按年份叠成一根柱子画出来 (排版), ⛔ 不拿列表自己数。缺的年份画空柱, 让时间轴连续。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { listYearCounts } from "@/api/v2/generated/browse/browse";
import type { MediaType, YearCount } from "@/api/v2/generated/model";
import { useMediaTypeLabel, useSection } from "@/components/desk";
import { privateDomain } from "@/components/browse/domains";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import s from "./Sections.module.css";

/** 柱子从下往上的颜色 (按类型的顺序) */
const TONES = [s.y0, s.y1, s.y2];
const DATED: MediaType[] = privateDomain.types.filter((x) => x.released).map((x) => x.mediaType);

export function LibraryStrip() {
  const t = useTranslations("private.library");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const { state } = useSection(() => Promise.all(DATED.map((mt) => listYearCounts(mt).then((r) => r?.items ?? []))));
  const series = state.status === "loaded" ? state.data : null;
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
      {series && <YearBars series={series} labels={DATED.map((mt) => typeLabel(mt))} />}
    </section>
  );
}

function YearBars({ series, labels }: { series: YearCount[][]; labels: string[] }) {
  const t = useTranslations("private.library");
  const years = series.flat().map((x) => x.year);
  if (!years.length) return null;
  const first = Math.min(...years);
  const last = Math.max(...years);
  const at = (k: number, y: number) => series[k].find((x) => x.year === y)?.count ?? 0;
  const cols = Array.from({ length: last - first + 1 }, (_, i) => first + i).map((y) => ({ y, v: series.map((_, k) => at(k, y)) }));
  const max = Math.max(1, ...cols.map((c) => c.v.reduce((a, b) => a + b, 0)));
  return (
    <div className={s.libH}>
      <div className={s.bars}>
        {cols.map(({ y, v }) => (
          <div key={y} title={t("yearTip", { year: y, detail: v.map((n, k) => `${labels[k]} ${n}`).join(" · ") })}>
            <span style={{ height: `${((v.reduce((a, b) => a + b, 0) / max) * 100).toFixed(1)}%` }}>
              {v
                .map((n, k) => (n ? <i key={k} className={TONES[k]} style={{ flex: n }} /> : null))
                .reverse()}
            </span>
            <small>{y % 5 === 0 ? String(y).slice(2) : ""}</small>
          </div>
        ))}
      </div>
      <div className={s.legend}>
        {labels.map((l, k) => (
          <span key={l}>
            <i className={TONES[k]} />
            {l}
          </span>
        ))}
        <em>{t("byYear")}</em>
      </div>
    </div>
  );
}
