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
 * ⭐ snapshot = 网页里已经带着的公开数据 (服务端取的, 见 server/homeSnapshot): 打开就有内容, 不再重取;
 *   没带的那一块照常自己取。音乐一段每次打开都随机, 不随网页带。
 */
import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { randomAlbums } from "@/api/v2/generated/browse/browse";
import type { LibraryOverview, MediaCard, MediaCardPage, MediaType } from "@/api/v2/generated/model";
import { LandscapeCard, ShelfRow, mapSeed, useMediaTypeLabel, useSection, type Seed, type Snapshot } from "@/components/desk";
import { cn } from "@/components/desk/cn";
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
import { HOME_CHIPS, HOME_TILES, fetchDramas, fetchTopAnime, type HomeBlocks } from "./homeBlocks";
import { cardStat, cardSubtitleParts } from "./cardSubtitle";
import { tagTiles } from "./tiles";
import { viewHref } from "./category/views";
import b from "@/components/browse/Browse.module.css";
import s from "./Home.module.css";

const RAIL = 14;

export function VideoHome({ snapshot }: { snapshot: Snapshot<HomeBlocks> | null }) {
  const t = useTranslations("home");
  const nav = useTranslations("nav");
  const tb = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const library = snapshot?.library;
  const counts = useLibraryCounts(library);
  const tagSeed = snapshot?.tags;
  useCrumbs([{ label: nav("home") }]);
  const all = (mt: MediaType) => (counts?.get(mt) !== undefined ? t("allN", { n: counts.get(mt) ?? 0 }) : t("all"));
  return (
    <>
      <HomeHero seed={snapshot?.featured} />
      <div className={cn(b.wide, s.rows)}>
        <TagChips seed={tagSeed} />
        <ContinueRow />
        <SeasonShelf more={{ label: all("anime"), href: videoDomain.browseHref("anime") }} seed={snapshot?.season} />
        <LoadedShelf
          head={{ title: t("movies"), sub: t("moviesSub"), more: { label: all("movie"), href: viewHref("movie", "released") } }}
          mediaType="movie"
          shape="landscape"
          load={() => loadReleased("movie")}
          seed={snapshot?.movies}
          cardsOf={itemsOf}
        />
        <TopTenShelf
          title={t("topAnime")}
          more={{ label: t("fullChart"), href: viewHref("anime", "rating") }}
          mediaType="anime"
          load={() => fetchTopAnime()}
          seed={snapshot?.topAnime}
        />
        <ShelfRow title={t("music")} sub={counts?.get("album") ? t("albumCount", { n: counts.get("album") ?? 0 }) : undefined} more={{ label: t("toMusic"), href: "/music" }}>
          <MusicBento />
          <div style={{ height: 22 }} />
          <LoadedRail mediaType="album" load={async () => (await randomAlbums({ limit: RAIL }))?.items ?? []} />
        </ShelfRow>
        <DramaRow seed={snapshot?.dramas} library={library} />
        <TileRow
          title={t("byTag")}
          sub={t("byTagSub")}
          load={() => Promise.all(HOME_TILES.map(([mt]) => loadTags(mt)))}
          tilesOf={(lists) => HOME_TILES.flatMap(([mt, n], i) => tagTiles(mt, lists[i].slice(0, n), typeLabel(mt), tb))}
          seed={mapSeed(tagSeed, (tags) => HOME_TILES.map(([mt]) => tags[mt] ?? []))}
        />
        <LibraryStrip seed={library} />
      </div>
    </>
  );
}

/** 主打位下面一行题材胶囊; 取不到就不出这一行 (同样的题材在下面「按题材逛」里, 那里会说没取到) */
function TagChips({ seed }: { seed?: Seed<HomeBlocks["tags"]> }) {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const { state } = useSection(
    () => Promise.all(HOME_CHIPS.map(([mt]) => loadTags(mt))),
    0,
    mapSeed(seed, (tags) => HOME_CHIPS.map(([mt]) => tags[mt] ?? [])),
  );
  if (state.status !== "loaded" || state.data.every((x) => x.length === 0)) return null;
  return (
    <nav className={s.qchips} aria-label={t("tagChips")}>
      {HOME_CHIPS.map(([mt, n], i) =>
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
function DramaRow({ seed, library }: { seed?: Seed<MediaCardPage>; library?: Seed<LibraryOverview> }) {
  const t = useTranslations("home");
  const counts = useLibraryCounts(library);
  const n = counts?.get("drama");
  return (
    <LoadedShelf
      head={{ title: t("dramas"), sub: n !== undefined ? t("count", { n }) : undefined, more: { label: t("allDramas"), href: videoDomain.browseHref("drama") } }}
      mediaType="drama"
      shape="landscape"
      load={() => fetchDramas()}
      seed={seed}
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
