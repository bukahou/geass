"use client";

/**
 * 首页 —— 内容在前: 访客看到的就是完整的首页, 每一块都来自公开接口。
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
import { listAnimeBySeason, listAnimeSeasons, listMediaTags, listRecentByType, listReleasedByType, queryAnimeV2, randomAlbums } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, SectionSkeleton, SectionFailure, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { Wrap } from "@/components/shell/PageHeader";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { useAuthStore } from "@/store/authStore";
import { MusicBento } from "@/components/music/MusicBento";
import { videoDomain } from "@/components/browse/domains";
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

/**
 * 本季新番: 季度清单 (后端按季度倒序、带每季作品数) 的第一季, 再取这一季的作品。
 * ⭐ 「哪一季算最新」「这一季有哪些」都由后端回答, ⛔ 前端不从混合列表里自己筛。
 */
function SeasonRow() {
  const t = useTranslations("home");
  const seasonName = useSeasonName();
  const { state, reload } = useSection(async () => {
    const latest = (await listAnimeSeasons())?.items[0];
    if (!latest) return null;
    const page = await listAnimeBySeason(latest.year, latest.season, { limit: 24 });
    return { year: latest.year, season: latest.season, count: latest.count, cards: page?.items ?? [] };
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
    <ShelfRow title={t("music")} sub={albums ? t("albumCount", { n: albums }) : undefined} more={{ label: t("toMusic"), href: "/music" }}>
      <MusicBento />
      <div style={{ height: 22 }} />
      <LoadedRail mediaType="album" load={async () => (await randomAlbums({ limit: RAIL }))?.items ?? []} />
    </ShelfRow>
  );
}

/** 按题材逛: 动漫与电影各取作品最多的 10 个题材, 点了进那一类的题材网格 */
function TagRows() {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const kinds: MediaType[] = ["anime", "movie"];
  const { state, reload } = useSection(() => Promise.all(kinds.map(async (mt) => (await listMediaTags(mt, { limit: 10 }))?.items ?? [])));
  if (state.status === "failed")
    return (
      <ShelfRow title={t("byTag")} noArrows>
        <SectionFailure onRetry={reload} />
      </ShelfRow>
    );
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

/** 片库有多少东西 (每类的数字都是后端给的, 不在前端加总) —— 结尾; 访客多一句"登录以后多什么" */
function LibraryStats() {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const authed = useAuthStore((st) => st.isAuthenticated);
  if (!counts) return null;
  const kinds: { mt: MediaType; href: string; unit: "works" | "albums" }[] = [
    ...videoDomain.types.map((x) => ({ mt: x.mediaType, href: videoDomain.browseHref(x.mediaType), unit: "works" as const })),
    { mt: "album", href: "/music", unit: "albums" },
  ];
  const shown = kinds.filter((k) => counts.get(k.mt) !== undefined);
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
