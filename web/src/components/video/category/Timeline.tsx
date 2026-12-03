"use client";

/**
 * 「哪一年、哪一季」: 每年一格, 四个点按季着色 (这一季片库里有番才上色); 点一年去「按季度」翻到那一年。
 * ⭐ 季度清单是后端给的 (新到旧, 带每季作品数); 这里只按年份分格, ⛔ 不重排。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { Season, SeasonRef } from "@/api/v2/generated/model";
import { SectionFailure, ShelfRow, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { loadSeasons } from "../catalog";
import { SEASONS, SEASON_COLOR, useSeasonName } from "../season";
import { viewHref } from "./views";
import s from "./Category.module.css";

/** 按年份分格: 年份的先后照清单里第一次出现的顺序; 每年记下有番的季, 以及点进去落到哪一季 (这一年最新的那季) */
function byYear(seasons: SeasonRef[]): { year: number; has: Set<Season>; land: Season }[] {
  const out: { year: number; has: Set<Season>; land: Season }[] = [];
  for (const x of seasons) {
    const g = out.find((y) => y.year === x.year);
    if (g) g.has.add(x.season);
    else out.push({ year: x.year, has: new Set([x.season]), land: x.season });
  }
  return out;
}

export function Timeline() {
  const t = useTranslations("browse");
  const seasonName = useSeasonName();
  const { state, reload } = useSection(loadSeasons);
  if (state.status === "loaded" && state.data.length === 0) return null;
  const years = state.status === "loaded" ? byYear(state.data) : [];
  return (
    <ShelfRow
      title={t("timeline")}
      sub={state.status === "loaded" ? t("seasonsN", { n: state.data.length }) : undefined}
      more={{ label: t("bySeason"), href: viewHref("anime", "season") }}
      noArrows
    >
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loading" && <div className={cn(s.tl, s.tlSk)} aria-busy="true" />}
      {state.status === "loaded" && (
        <>
          <div className={s.tl}>
            {years.map((y) => (
              <Link key={y.year} href={`${viewHref("anime", "season")}&season=${y.year}-${y.land}`} className={s.tlY}>
                <b>{y.year}</b>
                <span>
                  {SEASONS.map((k) => (
                    <i key={k} title={`${y.year} ${seasonName(k)}`} style={y.has.has(k) ? { background: SEASON_COLOR[k], boxShadow: "none" } : undefined} />
                  ))}
                </span>
              </Link>
            ))}
          </div>
          <div className={s.tlL}>
            {SEASONS.map((k) => (
              <span key={k}>
                <i style={{ background: SEASON_COLOR[k], boxShadow: "none" }} aria-hidden />
                {seasonName(k, "short")}
              </span>
            ))}
            <em>{t("timelineHint")}</em>
          </div>
        </>
      )}
    </ShelfRow>
  );
}
