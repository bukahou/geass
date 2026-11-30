"use client";

/**
 * 音乐首页 —— 方块组 (随便听听 / 今日一专 / 歌手) · 全部歌手 · 专辑 · 歌曲。点一首就开始放。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { listSongs, randomAlbums } from "@/api/v2/generated/browse/browse";
import { BlockSkeleton, DeskCover, SectionFailure, ShelfRow, useSection } from "@/components/desk";
import { PageHeader, Wrap } from "@/components/shell/PageHeader";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { CardGrid } from "@/components/browse/CardGrid";
import { MusicBento } from "./MusicBento";
import { SongRows } from "./SongRows";
import { useArtists } from "./useArtists";
import s from "./Music.module.css";

export function MusicHome() {
  const t = useTranslations("music.home");
  const counts = useLibraryCounts();
  return (
    <Wrap>
      <PageHeader title={t("title")} count={counts?.get("album")} sub={t("sub")} />
      <MusicBento />
      <ArtistGrid />
      <ShelfRow title={t("albums")} more={{ label: t("allAlbums"), href: "/music/albums" }} noArrows>
        <Albums />
      </ShelfRow>
      <ShelfRow title={t("songs")} more={{ label: t("allSongs"), href: "/music/songs" }} noArrows>
        <Songs />
      </ShelfRow>
    </Wrap>
  );
}

function ArtistGrid() {
  const t = useTranslations("music.home");
  const { state, reload } = useArtists();
  return (
    <ShelfRow title={t("artists")} sub={state.status === "loaded" && state.data.total !== undefined ? t("artistsN", { n: state.data.total }) : undefined} noArrows>
      {state.status === "loading" && <BlockSkeleton height={140} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && (
        <div className={s.faces}>
          {state.data.items.map((a) => (
            <Link key={a.name} href={`/music/artist/${encodeURIComponent(a.name)}`}>
              <DeskCover url={a.coverUrl} aspect={1} alt={a.name} />
              <span>{a.name}</span>
              <small>{t("albumCount", { n: a.albumCount })}</small>
            </Link>
          ))}
        </div>
      )}
    </ShelfRow>
  );
}

/** 专辑: 服务端随机, 不限分类, 每次打开都不一样 */
function Albums() {
  const { state, reload } = useSection(async () => (await randomAlbums({ limit: 14 }))?.items ?? []);
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  return <CardGrid cards={state.status === "loaded" ? state.data : []} mediaType="album" skeleton={state.status === "loading" ? 14 : 0} />;
}

function Songs() {
  const { state, reload } = useSection(async () => (await listSongs({ limit: 14 }))?.items ?? []);
  if (state.status === "loading") return <BlockSkeleton height={400} />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  return <SongRows songs={state.data} />;
}
