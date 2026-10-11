"use client";

/**
 * 音乐首页 (/music) —— 只放【会变的东西】, 穷举清单退到入口后面。
 *
 *     ┌ 今天一张 ─────────────────┐ ┌ 随便听听 30 首 ─────── [▶ 全部播放] [换一批] ┐
 *     │ [封面] 揽仙歌 · 许嵩 [▶][详情] │ │ 1 [▢] 曲名 / 歌手 · 专辑            4:15   │ (区内滚动)
 *     └──────────────────────────┘ └──────────────────────────────────────────┘
 *     歌手   (●)(●)(●)(●)(●) …
 *     专辑   [  ][  ][  ][  ][  ][  ]                       全部专辑 ›  全部歌曲 ›
 *            [  ][  ][  ][  ][  ][  ]   (两行, 服务端随机)
 *
 * # ⭐ 为什么不是"打开就是全部专辑" (用户 2026-09-16 为 iOS 定的, 理由是库的性质, 网页同样适用)
 * 「如果不导入新歌他们永远是固定的。因此全部的展示不应该放上来。」
 * 这个库是静态的, 一份穷举清单每次打开一模一样 —— 那一屏是死的。
 * 能让它"会变"的只有两个变量: 日期 (今天听) 与随机 (随便听听 / 分类货架)。
 *
 * ⭐ 随机都在服务端算 (/browse/album/random、/browse/song/random), ⛔ 前端不把全库拉下来自己挑。
 * ⭐ 改版 (B5, 按设计稿): 「随便听听」从一个按钮变成一列可见的歌 —— 先看到放什么再决定放不放;
 *   流行 / 古风两条分类货架合成一块不限分类的「专辑」(分类在专辑页的 facet 里仍可点)。
 */
import { ChannelArea } from "@/components/shell/ChannelArea";
import Link from "next/link";
import { useState } from "react";
import { Play, Shuffle } from "lucide-react";
import { useTranslations } from "next-intl";
import { listAlbumArtists, randomAlbums, randomSongs } from "@/api/v2/generated/browse/browse";
import { getTodayPick } from "@/api/v2/generated/me/me";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { ArtistSummary, MediaCard } from "@/api/v2/generated/model";
import { DeskCover, SectionFailure, Shelf, useSection } from "@/components/desk";
import { usePlayerStore } from "@/store/playerStore";
import { useAuthStore } from "@/store/authStore";
import { TwoRowGrid } from "@/components/video/TwoRowGrid";
import { songsToTracks } from "./songTrack";
import { SongRows } from "./SongRows";

export function MusicHome() {
  const t = useTranslations("music.home");
  return (
    <>
      <ChannelArea domain="music" />
      <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-10 px-4 py-6 min-[900px]:px-8">
        <div className="grid gap-5 min-[900px]:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)]">
          <TodayAlbum />
          <RandomSongs />
        </div>
        <ArtistRow />
        <section className="flex flex-col gap-4">
          {/* 「全部专辑 / 全部歌曲」是按钮 (设计稿 zone 工具按钮), 不是段尾的文字链接 */}
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="font-serif text-section font-extrabold text-ink">{t("albums")}</h2>
            <span className="flex-1" />
            <Link href="/music/albums" className="zone-tool">
              {t("allAlbums")}
            </Link>
            <Link href="/music/songs" className="zone-tool">
              {t("allSongs")}
            </Link>
          </div>
          <RandomAlbumGrid />
        </section>
      </div>
    </>
  );
}

/** 今天听 —— /me/today 的专辑那一格; 确定性挑选 (用户 + JST 当天), 所以写"明天换" */
function TodayAlbum() {
  const t = useTranslations("music.home");
  const playQueue = usePlayerStore((s) => s.playQueue);
  // ⭐ 今天听是按用户挑的 (/me/today): 访客没有, 这一格不出现
  const authed = useAuthStore((s) => s.isAuthenticated);
  const { state } = useSection(async () => (authed ? ((await getTodayPick())?.album ?? null) : null), authed ? 1 : 0);
  if (state.status !== "loaded" || !state.data) {
    return <div className={state.status === "loading" ? "skeleton h-40 flex-1 rounded-card" : "hidden"} aria-busy={state.status === "loading"} />;
  }
  const album: MediaCard = state.data;

  // ⭐ 点播放时才去取曲目 (专辑卡片不带曲目), 首屏不为一个可能不点的按钮多打一次请求
  async function playAlbum() {
    const d = await getMediaDetail("album", album.mediaId);
    playQueue(
      d.episodes.map((ep) => ({
        key: `${album.mediaId}-${ep.num}`,
        title: ep.title || album.title,
        artist: album.artist,
        coverUrl: album.coverUrl,
        src: ep.url,
        durationSeconds: ep.durationSeconds,
        lyrics: ep.lyrics,
        albumId: album.mediaId,
        albumTitle: album.title,
      })),
    );
  }

  return (
    <section className="flex flex-1 items-center gap-5 rounded-card border-[0.5px] border-line bg-raised p-4">
      <div className="w-32 shrink-0 min-[600px]:w-40">
        <DeskCover url={album.coverUrl} aspect={1} alt={album.title} />
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <div className="flex items-center gap-2">
          <span className="eyebrow">{t("today")}</span>
          <span className="flex-1" />
          <span className="font-mono text-more text-muted">{t("tomorrow")}</span>
        </div>
        <h2 className="line-clamp-2 font-serif text-section font-extrabold text-ink">{album.title}</h2>
        {album.artist && <p className="truncate text-row-title text-muted">{album.artist}</p>}
        <div className="mt-1 flex gap-2">
          <button
            type="button"
            onClick={playAlbum}
            className="inline-flex items-center gap-1.5 rounded-full bg-cta-fill px-4 py-1.5 text-caption font-semibold text-cta-ink"
          >
            <Play className="size-3.5 fill-current" />
            {t("play")}
          </button>
          <Link
            href={`/music/album/${album.mediaId}`}
            className="rounded-full border-[0.5px] border-line px-4 py-1.5 text-caption text-ink hover:bg-sunken"
          >
            {t("detail")}
          </Link>
        </div>
      </div>
    </section>
  );
}

/** 随便听听 —— 服务端随机 30 首, 列出来可逐首点; 「换一批」重新抽 */
function RandomSongs() {
  const t = useTranslations("music.home");
  const playQueue = usePlayerStore((s) => s.playQueue);
  const [round, setRound] = useState(0);
  const { state, reload } = useSection(async () => (await randomSongs({ limit: 30 }))?.items ?? [], round);
  const songs = state.status === "loaded" ? state.data : [];
  return (
    <section className="flex min-w-0 flex-col rounded-card border-[0.5px] border-line bg-raised p-4">
      <div className="mb-2 flex flex-wrap items-center gap-3">
        <h2 className="font-serif text-section font-extrabold text-ink">{t("shuffle")}</h2>
        {songs.length > 0 && <span className="font-mono text-numeric text-faint">{t("songCount", { n: songs.length })}</span>}
        <span className="flex-1" />
        <button
          type="button"
          disabled={!songs.length}
          onClick={() => playQueue(songsToTracks(songs), 0)}
          className="inline-flex items-center gap-1.5 rounded-full bg-cta-fill px-4 py-1.5 text-caption font-semibold text-cta-ink disabled:opacity-50"
        >
          <Play className="size-3.5 fill-current" />
          {t("playAll")}
        </button>
        <button
          type="button"
          onClick={() => setRound((r) => r + 1)}
          className="inline-flex items-center gap-1.5 rounded-full border-[0.5px] border-line px-3 py-1.5 text-caption text-ink hover:bg-sunken"
        >
          <Shuffle className="size-3.5" />
          {t("reshuffle")}
        </button>
      </div>
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loading" && <div className="skeleton h-64 rounded-card" aria-busy />}
      {state.status === "loaded" && (
        <div className="max-h-[330px] overflow-y-auto">
          <SongRows songs={songs} />
        </div>
      )}
    </section>
  );
}

/** 歌手一排 —— 来自歌手目录端点 (聚合在后端, 按专辑数倒序) */
function ArtistRow() {
  const t = useTranslations("music.home");
  const { state, reload } = useSection(async () => (await listAlbumArtists())?.items ?? []);
  return (
    <section className="flex flex-col gap-3">
      <h2 className="font-serif text-section font-extrabold text-ink">{t("artists")}</h2>
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && (
        <Shelf
          items={state.data}
          itemKey={(a) => a.name}
          // ⚠️ Shelf 按类型的封面朝向定卡宽; 歌手头像是方的, 借"竖版那一档"只为拿到 posterWidth 本身 (112),
          //   不是说歌手是动漫。⛔ 不要改成 "album": 那一档会把宽度放大到 1.5 倍
          posterWidth={112}
          mediaType="anime"
          renderItem={(a) => <ArtistTile artist={a} />}
          label={t("artists")}
        />
      )}
    </section>
  );
}

function ArtistTile({ artist }: { artist: ArtistSummary }) {
  const t = useTranslations("music.home");
  return (
    <Link href={`/music/artist/${encodeURIComponent(artist.name)}`} className="group flex flex-col items-center gap-2 text-center">
      {/* 歌手用圆形, 与专辑的方形区分开 —— 一眼分清"这是人"还是"这是一张专辑" */}
      <div className="w-full overflow-hidden rounded-full transition-transform group-hover:-translate-y-1">
        <DeskCover url={artist.coverUrl} aspect={1} alt={artist.name} className="rounded-full" />
      </div>
      <span className="w-full truncate text-card-title font-medium text-ink group-hover:text-accent-text">{artist.name}</span>
      <span className="font-mono text-numeric text-faint">{t("albumCount", { n: artist.albumCount })}</span>
    </Link>
  );
}

/** 专辑两行 —— 服务端随机, 不限分类, 每次打开都不一样 */
function RandomAlbumGrid() {
  const { state, reload } = useSection(async () => (await randomAlbums({ limit: 24 }))?.items ?? []);
  return state.status === "failed" ? (
    <SectionFailure onRetry={reload} />
  ) : (
    <TwoRowGrid items={state.status === "loaded" ? state.data : null} skeletonType="album" />
  );
}
