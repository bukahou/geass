"use client";

/**
 * 本季新番: 季度清单 (后端按季度倒序、带每季作品数) 的第一季, 再取这一季的作品。
 * ⭐ 「哪一季算最新」「这一季有哪些」都由后端回答, ⛔ 前端不从混合列表里自己筛。首页与动画「推荐」共用。
 */
import { useTranslations } from "next-intl";
import { listAnimeBySeason } from "@/api/v2/generated/browse/browse";
import { LoadedShelf } from "./LoadedShelf";
import { loadSeasons } from "./catalog";
import { SEASON_COLOR, useSeasonName } from "./season";

export function SeasonShelf({ more, first }: { more: { label: string; href: string }; first?: boolean }) {
  const t = useTranslations("home");
  const seasonName = useSeasonName();
  return (
    <LoadedShelf
      first={first}
      mediaType="anime"
      load={async () => {
        const latest = (await loadSeasons())[0];
        if (!latest) return null;
        const page = await listAnimeBySeason(latest.year, latest.season, { limit: 24 });
        return { ...latest, cards: page?.items ?? [] };
      }}
      cardsOf={(d) => d?.cards ?? []}
      loadingHead={{ title: t("seasonNewLoading"), more }}
      head={(d) => ({
        title: d ? t("seasonNew", { year: d.year, season: seasonName(d.season) }) : "",
        sub: d ? [seasonName(d.season, "months"), d.count ? t("count", { n: d.count }) : null].filter(Boolean).join(" · ") : undefined,
        dot: d ? SEASON_COLOR[d.season] : undefined,
        more,
      })}
    />
  );
}
