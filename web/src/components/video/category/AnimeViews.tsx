"use client";

/**
 * 动画的两种特别视图:
 *   按季度  时间河 (往下滚就是往回翻时间); 带 &season=2024-autumn 时只看那一季
 *   按评分  「只看 全部 / 已完结 / 连载中」+ 前十画成名次片架 + 其余排成网格 (同一个列表, 名次 = 位置)
 */
import { useTranslations } from "next-intl";
import { listAnimeBySeason, queryAnimeV2 } from "@/api/v2/generated/browse/browse";
import type { Season } from "@/api/v2/generated/model";
import { ShelfRow, TopTen } from "@/components/desk";
import { CompletedChips, type HrefPatch } from "@/components/browse/Filters";
import { SeasonRiver } from "@/components/browse/SeasonRiver";
import { PosterGrid } from "../PosterGrid";
import { cardSubtitleParts } from "../cardSubtitle";
import { useSeasonName } from "../season";
import s from "./Category.module.css";

const PAGE_SIZE = 40;
const TOP = 10;

export function AnimeSeasons({ season, href }: { season: { year: number; season: Season } | null; href: HrefPatch }) {
  const seasonName = useSeasonName();
  if (!season) return <SeasonRiver seasonHref={(y, x) => href({ season: `${y}-${x}` })} />;
  return (
    <>
      <h2 className={s.seasonTitle}>
        {season.year} {seasonName(season.season)}
        <span>{seasonName(season.season, "months")}</span>
      </h2>
      <PosterGrid key={`${season.year}-${season.season}`} skeletonType="anime" loadPage={(cursor) => listAnimeBySeason(season.year, season.season, { limit: PAGE_SIZE, cursor })} />
    </>
  );
}

export function AnimeRating({ completed, href }: { completed: string | null; href: HrefPatch }) {
  const t = useTranslations("browse");
  const isCompleted = completed === "1" ? true : completed === "0" ? false : undefined;
  return (
    <>
      <CompletedChips value={completed} href={href} />
      <PosterGrid
        key={`rating-${completed ?? ""}`}
        skeletonType="anime"
        loadPage={(cursor) => queryAnimeV2({ order: "rating_desc", isCompleted, limit: PAGE_SIZE, cursor })}
        lead={{
          count: TOP,
          render: (cards) => (
            <ShelfRow title={t("top10")} first className={s.lead}>
              <TopTen cards={cards} label={t("top10")} subtitle={(c) => cardSubtitleParts(c, t).map((x) => x.text).join(" · ")} />
            </ShelfRow>
          ),
        }}
      />
    </>
  );
}
