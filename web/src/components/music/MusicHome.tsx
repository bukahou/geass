"use client";

/**
 * 音乐 (/music, 页签「推荐」)。自上而下:
 *   页头 (专辑封面作底) + 页签 → 随便听听 + 今日一专 → 歌手 (一排大圆头像) → 最新专辑
 *   → 专辑最多的两位歌手各一排 → 歌曲 (两栏)
 *
 * ⭐ 每一排各取各的: 一排失败只在那一排说、只重试那一排; 一排没有内容就整排不出现。
 * ⭐ 「专辑最多的两位」= 歌手目录的前两位 (后端按专辑数排好), ⛔ 前端不重排。
 * ⚠️ 「最新专辑」按发行日 (后端 album 的 /recent 口径就是发行日, 入库时间没有意义), 所以标题不写「最近入库」。
 */
import { useTranslations } from "next-intl";
import { BlockSkeleton, SectionFailure, ShelfRow, useSection } from "@/components/desk";
import { useCrumbs } from "@/components/shell/chrome";
import { MusicBento } from "./MusicBento";
import { MusicHero } from "./MusicHero";
import { ArtistRail } from "./ArtistRail";
import { AlbumShelf } from "./AlbumShelf";
import { SongRows } from "./SongRows";
import { useArtists } from "./useArtists";
import { artistAlbumsPage, recentAlbums, songsPage } from "./musicData";
import s from "./Music.module.css";

export function MusicHome() {
  const t = useTranslations("music.home");
  useCrumbs([{ label: t("title") }]);
  const { state } = useArtists();
  const total = state.status === "loaded" ? state.data.total : undefined;
  const top = state.status === "loaded" ? state.data.items.slice(0, 2) : [];
  return (
    <>
      <MusicHero tab="home" sub={total !== undefined ? t("heroSub", { n: total }) : t("heroSubPlain")} />
      <div className={s.page}>
        <div className={s.first}>
          <MusicBento withArtists={false} />
        </div>
        <ArtistRail />
        <AlbumShelf title={t("latest")} sub={t("byRelease")} more={{ label: t("allAlbums"), href: "/music/albums" }} load={() => recentAlbums(16)} />
        {top.map((a) => (
          <AlbumShelf
            key={a.name}
            title={t("artistAlbums", { name: a.name })}
            sub={t("albumCount", { n: a.albumCount })}
            more={{ label: t("artistPage"), href: `/music/artist/${encodeURIComponent(a.name)}` }}
            load={() => artistAlbumsPage(a.name, undefined, 16)}
          />
        ))}
        <Songs />
      </div>
    </>
  );
}

function Songs() {
  const t = useTranslations("music.home");
  const { state, reload } = useSection(async () => (await songsPage(undefined, 14))?.items ?? []);
  if (state.status === "loaded" && state.data.length === 0) return null;
  return (
    <ShelfRow title={t("songs")} more={{ label: t("allSongs"), href: "/music/songs" }} noArrows>
      {state.status === "loading" && <BlockSkeleton height={420} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && <SongRows songs={state.data} two />}
    </ShelfRow>
  );
}
