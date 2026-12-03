"use client";

/**
 * 片库一条 (首页收尾): 四个数量 + 动画与电影各年份的作品数柱图。
 *
 * ⭐ 数量取自片库总览 (与左边栏同一次请求), 各年份的作品数取自 /browse/{type}/years —— 都是后端数好的,
 *   ⛔ 前端不拿列表自己数。这里只把两组数画成一张叠起来的柱图。
 * ⭐ 柱图的横轴从 EARLIEST_YEAR 起逐年排, 更早的并成最左一柱 —— 早年作品零星, 逐年排会把图拉成一长条空白。
 *   这是画图的取舍 (怎么分柱), 不改变任何一个数。
 * ⭐ 柱图没取到只在它自己的位置说一句、能重试; 数量取不到就不显示 (⛔ 不显示 0)。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { listYearCounts } from "@/api/v2/generated/browse/browse";
import type { MediaType, YearCount } from "@/api/v2/generated/model";
import { useMediaTypeLabel, useSection } from "@/components/desk";
import { videoDomain } from "@/components/browse/domains";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import s from "./Home.module.css";

const EARLIEST_YEAR = 2000;

export function LibraryStrip() {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const kinds: { mt: MediaType; href: string }[] = [...videoDomain.types.map((x) => ({ mt: x.mediaType, href: videoDomain.browseHref(x.mediaType) })), { mt: "album", href: "/music" }];
  const shown = counts ? kinds.filter((k) => counts.get(k.mt) !== undefined) : [];
  return (
    <section className={s.lib} aria-label={t("library")}>
      <div className={s.libN}>
        {shown.map((k) => (
          <Link key={k.mt} href={k.href}>
            <b>{counts?.get(k.mt)}</b>
            <span>{k.mt === "album" ? t("libAlbums") : t("libWorks", { type: typeLabel(k.mt) })}</span>
          </Link>
        ))}
      </div>
      <YearHistogram />
    </section>
  );
}

type Column = { label: string; year: number | null; anime: number; movie: number };

function YearHistogram() {
  const t = useTranslations("home");
  const { state, reload } = useSection(() => Promise.all((["anime", "movie"] as const).map(async (mt) => (await listYearCounts(mt))?.items ?? [])));
  if (state.status === "loading") return <div className={s.yh} aria-busy="true" />;
  if (state.status === "failed")
    return (
      <div className={s.yhFail}>
        <span>{t("yearsFailed")}</span>
        <button type="button" onClick={reload}>
          {t("retry")}
        </button>
      </div>
    );
  const cols = columns(state.data[0], state.data[1], t("earlier"));
  if (cols.length === 0) return null;
  const max = Math.max(...cols.map((c) => c.anime + c.movie), 1);
  return (
    <div className={s.yhBox}>
      <div className={s.yh} role="img" aria-label={t("yearsLabel")}>
        {cols.map((c) => (
          <div key={c.label} title={t("yearTip", { year: c.year === null ? c.label : t("yearN", { y: c.year }), anime: c.anime, movie: c.movie })}>
            <span className={s.st} style={{ height: `${((c.anime + c.movie) / max) * 100}%` }}>
              <i style={{ flex: c.movie }} />
              <b style={{ flex: c.anime }} />
            </span>
            <small>{c.year === null ? t("earlyShort") : c.year % 5 === 0 ? String(c.year).slice(2) : ""}</small>
          </div>
        ))}
      </div>
      <div className={s.yhL}>
        <span>
          <i className={s.la} />
          {t("legendAnime")}
        </span>
        <span>
          <i className={s.lm} />
          {t("legendMovie")}
        </span>
        <em>{t("yearsNote", { year: EARLIEST_YEAR })}</em>
      </div>
    </div>
  );
}

/** 两组「年份 → 作品数」排成柱: EARLIEST_YEAR 以前并成一柱, 之后逐年 (没有作品的年份是空柱, 横轴才连续) */
function columns(anime: YearCount[], movie: YearCount[], earlierLabel: string): Column[] {
  const byYear = new Map<number, { anime: number; movie: number }>();
  for (const x of anime) byYear.set(x.year, { anime: x.count, movie: 0 });
  for (const x of movie) byYear.set(x.year, { anime: byYear.get(x.year)?.anime ?? 0, movie: x.count });
  if (byYear.size === 0) return [];
  const years = [...byYear.keys()];
  const last = Math.max(...years);
  const early: Column = { label: earlierLabel, year: null, anime: 0, movie: 0 };
  for (const [y, v] of byYear) {
    if (y >= EARLIEST_YEAR) continue;
    early.anime += v.anime;
    early.movie += v.movie;
  }
  const out: Column[] = early.anime + early.movie > 0 ? [early] : [];
  for (let y = EARLIEST_YEAR; y <= last; y++) {
    const v = byYear.get(y) ?? { anime: 0, movie: 0 };
    out.push({ label: String(y), year: y, ...v });
  }
  return out;
}
