"use client";

/**
 * 首页 —— 内容在前: 访客看到的就是完整的首页, 每一块都来自公开接口。
 *
 *   主打位 (整屏剧照: 今日一影 + 新到, /browse/featured)
 *   题材胶囊 (动画 6 · 电影 5)
 *   [登录且有内容] 接着看 (横版卡 + 进度)
 *   本季新番 (竖版) · 最新上映的电影 (横版) · 评分最高的十部动画 (名次)
 *   音乐 (随便听听 / 今日一专 / 歌手 + 专辑一排) · 剧集 (5 张横版铺满)
 *   按题材逛 (10 个图块) · 片库一条 (四个数量 + 各年份作品数)
 *
 * ⭐ 每块各打自己那一条端点, 各自成败 (一块失败只重试那一块; 取回来是空的整块不出现)。
 * ⭐ 登录不换版面: 只多「接着看」一排与卡片上的「在追 / 已收藏」。
 */
import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { listRecentByType, queryAnimeV2, randomAlbums } from "@/api/v2/generated/browse/browse";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { LandscapeCard, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { videoDomain } from "@/components/browse/domains";
import { MusicBento } from "@/components/music/MusicBento";
import { useCrumbs } from "@/components/shell/chrome";
import { workHref } from "@/components/shell/routes";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { useCardMarks } from "@/components/me/useCardMarks";
import { LoadedRail } from "./CardRail";
import { ContinueRow } from "./ContinueRow";
import { HomeHero } from "./HomeHero";
import { LibraryStrip } from "./LibraryStrip";
import { LoadedShelf, itemsOf } from "./LoadedShelf";
import { SeasonShelf } from "./SeasonShelf";
import { TileRow } from "./TileRow";
import { TopTenShelf } from "./TopTenShelf";
import { loadReleased, loadTags } from "./catalog";
import { cardStat, cardSubtitleParts } from "./cardSubtitle";
import { tagTiles } from "./tiles";
import { viewHref } from "./category/views";
import b from "@/components/browse/Browse.module.css";
import s from "./Home.module.css";

const RAIL = 14;
/** 胶囊与图块各取每类作品最多的前几个题材 (清单顺序是后端按作品数排好的) */
const CHIPS: [MediaType, number][] = [
  ["anime", 6],
  ["movie", 5],
];
const TILES: [MediaType, number][] = [
  ["anime", 5],
  ["movie", 5],
];

export function VideoHome() {
  const t = useTranslations("home");
  const nav = useTranslations("nav");
  const tb = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  useCrumbs([{ label: nav("home") }]);
  const all = (mt: MediaType) => (counts?.get(mt) !== undefined ? t("allN", { n: counts.get(mt) ?? 0 }) : t("all"));
  return (
    <>
      <HomeHero />
      <div className={b.wide}>
        <TagChips />
        <ContinueRow />
        <SeasonShelf more={{ label: all("anime"), href: videoDomain.browseHref("anime") }} />
        <LoadedShelf
          head={{ title: t("movies"), sub: t("moviesSub"), more: { label: all("movie"), href: viewHref("movie", "released") } }}
          mediaType="movie"
          shape="landscape"
          load={() => loadReleased("movie")}
          cardsOf={itemsOf}
        />
        <TopTenShelf
          title={t("topAnime")}
          more={{ label: t("fullChart"), href: viewHref("anime", "rating") }}
          mediaType="anime"
          load={() => queryAnimeV2({ order: "rating_desc", limit: 10 })}
        />
        <ShelfRow title={t("music")} sub={counts?.get("album") ? t("albumCount", { n: counts.get("album") ?? 0 }) : undefined} more={{ label: t("toMusic"), href: "/music" }}>
          <MusicBento />
          <div style={{ height: 22 }} />
          <LoadedRail mediaType="album" load={async () => (await randomAlbums({ limit: RAIL }))?.items ?? []} />
        </ShelfRow>
        <DramaRow />
        <TileRow
          title={t("byTag")}
          sub={t("byTagSub")}
          load={async () => {
            const lists = await Promise.all(TILES.map(([mt]) => loadTags(mt)));
            return TILES.flatMap(([mt, n], i) => tagTiles(mt, lists[i].slice(0, n), typeLabel(mt), tb));
          }}
        />
        <LibraryStrip />
      </div>
    </>
  );
}

/** 主打位下面一行题材胶囊; 取不到就不出这一行 (同样的题材在下面「按题材逛」里, 那里会说没取到) */
function TagChips() {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const { state } = useSection(() => Promise.all(CHIPS.map(([mt]) => loadTags(mt))));
  if (state.status !== "loaded" || state.data.every((x) => x.length === 0)) return null;
  return (
    <nav className={s.qchips} aria-label={t("tagChips")}>
      {CHIPS.map(([mt, n], i) =>
        state.data[i].length ? (
          <span key={mt} style={{ display: "contents" }}>
            {i > 0 && <i aria-hidden />}
            <b>{typeLabel(mt)}</b>
            {state.data[i].slice(0, n).map((tag) => (
              <Link key={tag.id} href={videoDomain.browseHref(mt, { tag: tag.id })} className={s.qc}>
                {tag.name}
                <ChevronRight aria-hidden />
              </Link>
            ))}
          </span>
        ) : null,
      )}
    </nav>
  );
}

/** 剧集: 一行 5 张横版卡铺满 (不翻页) */
function DramaRow() {
  const t = useTranslations("home");
  const counts = useLibraryCounts();
  const n = counts?.get("drama");
  return (
    <LoadedShelf
      head={{ title: t("dramas"), sub: n !== undefined ? t("count", { n }) : undefined, more: { label: t("allDramas"), href: videoDomain.browseHref("drama") } }}
      mediaType="drama"
      shape="landscape"
      load={() => listRecentByType("drama", { limit: 5 })}
      cardsOf={itemsOf}
      noArrows
      render={(cards) => <DramaFit cards={cards} />}
    />
  );
}

function DramaFit({ cards }: { cards: MediaCard[] }) {
  const tb = useTranslations("browse");
  const mark = useCardMarks(cards);
  return (
    <ul className={s.fit}>
      {cards.map((c) => (
        <li key={c.mediaId}>
          <Link href={workHref(c.mediaType, c.mediaId)}>
            <LandscapeCard card={c} subtitle={cardSubtitleParts(c, tb)} stat={cardStat(c, tb)} badge={mark(c)} />
          </Link>
        </li>
      ))}
    </ul>
  );
}
