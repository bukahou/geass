"use client";

/**
 * 片库一条 (首页收尾): 四个数量 + 动画与电影各年份的作品数柱图 —— 都来自同一次 /browse/library (与左边栏共用)。
 *
 * ⭐ 都是后端数好的, ⛔ 前端不拿列表自己数。柱图的分柱 (哪几类、从哪一年逐年画、更早的并成一柱) 也由后端给 (publicYears),
 *   画法与私密首页共用 YearBars, 这里只给公开这边的配色。
 * ⭐ 数量 / 柱图取不到就不显示 (⛔ 不显示 0); 有几类没取到时说是哪几类, 给重试。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { LibraryOverview, MediaType } from "@/api/v2/generated/model";
import { MissingNote, useMediaTypeLabel, type Seed } from "@/components/desk";
import { videoDomain } from "@/components/browse/domains";
import { YearBars } from "@/components/browse/YearBars";
import { useLibraryCounts, useLibraryMissing, useYearChart } from "@/components/shell/useLibraryCounts";
import s from "./Home.module.css";

/** counts 第 k 项的颜色 (后端顺序: 动画在下、电影在上) */
const LOOK = { box: s.yhBox, bars: s.yh, stack: s.st, legend: s.yhL, tones: [s.t0, s.t1] };

export function LibraryStrip({ seed }: { seed?: Seed<LibraryOverview> }) {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts(seed);
  const years = useYearChart("public", seed);
  const kinds: { mt: MediaType; href: string }[] = [...videoDomain.types.map((x) => ({ mt: x.mediaType, href: videoDomain.browseHref(x.mediaType) })), { mt: "album", href: "/music" }];
  const { missing, refill } = useLibraryMissing(kinds.map((k) => k.mt));
  const shown = counts ? kinds.filter((k) => counts.get(k.mt) !== undefined) : [];
  return (
    <section className={s.lib} aria-label={t("library")}>
      <MissingNote parts={missing} onRetry={refill} className={s.libMissing} />
      <div className={s.libN}>
        {shown.map((k) => (
          <Link key={k.mt} href={k.href}>
            <b>{counts?.get(k.mt)}</b>
            <span>{k.mt === "album" ? t("libAlbums") : t("libWorks", { type: typeLabel(k.mt) })}</span>
          </Link>
        ))}
      </div>
      {years && <YearBars chart={years} look={LOOK} />}
    </section>
  );
}
