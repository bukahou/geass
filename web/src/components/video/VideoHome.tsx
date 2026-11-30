"use client";

/**
 * 首页 —— 内容在前 (用户 2026-11-30): 访客看到的就是完整的首页, 每一块都来自公开接口。
 *
 *   主打位 (今日一影 + 新入库, /browse/featured)
 *   [登录后] 接着看
 *   本季新番 · 最新上映的电影 · 音乐 (随便听听 / 今日一专 / 歌手 / 专辑) · 评分最高的动漫 · 剧集
 *   按题材逛 · 片库数量
 *
 * ⭐ 每块各打自己那一条端点, 各自成败 (一块失败只重试那一块)。
 * ⭐ 登录不换版面: 只多「接着看」一排与卡片上的「在追 / 已收藏」。
 */
import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { listAnimeAcrossSeasons, listAnimeSeasons, listMediaTags, listRecentByType, listReleasedByType, queryAnimeV2, randomAlbums } from "@/api/v2/generated/browse/browse";
import type { MediaType, Season } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, SectionSkeleton, SectionFailure, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { Wrap } from "@/components/shell/PageHeader";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { useAuthStore } from "@/store/authStore";
import { MusicBento } from "@/components/music/MusicBento";
import { CardRail, LoadedRail } from "./CardRail";
import { ContinueStrip } from "./ContinueStrip";
import { HomeHero } from "./HomeHero";
import { SEASON_COLOR, useSeasonName } from "./season";
import s from "./Home.module.css";

const RAIL = 14;

export function VideoHome() {
  const t = useTranslations("home");
  return (
    <>
      <HomeHero />
      <Wrap>
        <ContinueStrip />
        <SeasonRow />
        <ShelfRow title={t("movies")} sub={t("moviesSub")} more={{ label: t("allMovies"), href: "/video?type=movie" }}>
          <LoadedRail mediaType="movie" load={async () => (await listReleasedByType("movie", { limit: RAIL }))?.items ?? []} />
        </ShelfRow>
        <MusicRow />
        <ShelfRow title={t("topAnime")} more={{ label: t("fullChart"), href: "/video?type=anime&view=rating" }}>
          <LoadedRail mediaType="anime" ranked load={async () => (await queryAnimeV2({ order: "rating_desc", limit: 12 }))?.items ?? []} />
        </ShelfRow>
        <ShelfRow title={t("dramas")} more={{ label: t("allDramas"), href: "/video?type=drama" }}>
          <LoadedRail mediaType="drama" load={async () => (await listRecentByType("drama", { limit: RAIL }))?.items ?? []} />
        </ShelfRow>
        <TagRows />
        <LibraryStats />
      </Wrap>
    </>
  );
}

/** 本季新番: 跨季度列表的第一页里属于最新那一季的作品; 这一季有几部取自季度清单 (后端统计) */
function SeasonRow() {
  const t = useTranslations("home");
  const seasonName = useSeasonName();
  const { state, reload } = useSection(async () => {
    const [page, seasons] = await Promise.all([listAnimeAcrossSeasons({ limit: 24 }), listAnimeSeasons().catch(() => null)]);
    const items = page?.items ?? [];
    const first = items[0];
    if (!first) return null;
    const count = seasons?.items.find((x) => x.year === first.year && x.season === first.season)?.count;
    return { year: first.year, season: first.season as Season, count, cards: items.filter((x) => x.year === first.year && x.season === first.season).map((x) => x.card) };
  });
  if (state.status === "loaded" && !state.data) return null;
  const d = state.status === "loaded" ? state.data : null;
  return (
    <ShelfRow
      title={d ? t("seasonNew", { year: d.year, season: seasonName(d.season) }) : t("seasonNewLoading")}
      sub={d ? [seasonName(d.season, "months"), d.count ? t("count", { n: d.count }) : null].filter(Boolean).join(" · ") : undefined}
      dot={d ? SEASON_COLOR[d.season] : undefined}
      more={{ label: t("allAnime"), href: "/video?type=anime" }}
    >
      {state.status === "loading" && <SectionSkeleton mediaType="anime" />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {d && <CardRail cards={d.cards} mediaType="anime" />}
    </ShelfRow>
  );
}

function MusicRow() {
  const t = useTranslations("home");
  const counts = useLibraryCounts();
  const albums = counts?.get("album");
  return (
    <ShelfRow title={t("music")} sub={albums ? t("albumCount", { n: albums }) : undefined} more={{ label: t("toMusic"), href: "/music" }} noArrows>
      <MusicBento />
      <div style={{ height: 22 }} />
      <LoadedRail mediaType="album" load={async () => ((await randomAlbums({ limit: RAIL }))?.items ?? []).filter((a) => a.coverUrl)} />
    </ShelfRow>
  );
}

/** 按题材逛: 动漫与电影各取作品最多的 10 个题材, 点了进那一类的题材网格 */
function TagRows() {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const kinds: MediaType[] = ["anime", "movie"];
  const { state } = useSection(() => Promise.all(kinds.map((mt) => listMediaTags(mt, { limit: 10 }).then((r) => r?.items ?? [], () => []))));
  if (state.status !== "loaded" || state.data.every((x) => x.length === 0)) return null;
  return (
    <ShelfRow title={t("byTag")} noArrows>
      <div className={s.tagrows}>
        {kinds.map((mt, i) =>
          state.data[i].length ? (
            <div key={mt}>
              <b>{typeLabel(mt)}</b>
              <ChipRow>
                {state.data[i].map((tag) => (
                  <ScopeChip key={tag.id} href={`/video?type=${mt}&tag=${tag.id}`} count={tag.count}>
                    {tag.name}
                  </ScopeChip>
                ))}
              </ChipRow>
            </div>
          ) : null,
        )}
      </div>
    </ShelfRow>
  );
}

/** 片库有多少东西 —— 版权页式的结尾; 访客多一句"登录以后多什么" */
function LibraryStats() {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const authed = useAuthStore((st) => st.isAuthenticated);
  if (!counts) return null;
  const kinds: { mt: MediaType; href: string; unit: "works" | "albums" }[] = [
    { mt: "anime", href: "/video?type=anime", unit: "works" },
    { mt: "movie", href: "/video?type=movie", unit: "works" },
    { mt: "drama", href: "/video?type=drama", unit: "works" },
    { mt: "album", href: "/music", unit: "albums" },
  ];
  const shown = kinds.filter((k) => counts.get(k.mt) !== undefined);
  const total = shown.reduce((sum, k) => sum + (counts.get(k.mt) ?? 0), 0);
  return (
    <>
      <div className={s.stats}>
        {shown.map((k) => (
          <Link key={k.mt} href={k.href}>
            <span className={s.lb}>
              {typeLabel(k.mt)}
              <ChevronRight />
            </span>
            <span className={s.n}>
              {counts.get(k.mt)}
              <small>{t(`unit.${k.unit}`)}</small>
            </span>
          </Link>
        ))}
      </div>
      <div className={s.foot}>
        <span>{t("libraryTotal", { n: total })}</span>
        {!authed && (
          <span>
            {t("loginPerks")}
            <Link href="/login">{t("login")}</Link>
          </span>
        )}
      </div>
    </>
  );
}
