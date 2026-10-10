"use client";

/**
 * 音乐首页 (/music) —— 只放【会变的东西】, 穷举清单退到入口后面。
 *
 *     今天听  ┌────┐ 揽仙歌 · 许嵩          [▶ 播放] [详情]      明天换
 *             └────┘
 *     [🔀 随便听听]                                  全部专辑 ›  全部歌曲 ›
 *     歌手   (●)(●)(●)(●)(●) …
 *     流行   [  ][  ][  ][  ][  ][  ]
 *     古风   [  ][  ][  ][  ][  ][  ]
 *
 * # ⭐ 为什么不是"打开就是全部专辑" (用户 2026-09-16 为 iOS 定的, 理由是库的性质, 网页同样适用)
 * 「如果不导入新歌他们永远是固定的。因此全部的展示不应该放上来。」
 * 这个库是静态的, 一份穷举清单每次打开一模一样 —— 那一屏是死的。
 * 能让它"会变"的只有两个变量: 日期 (今天听) 与随机 (随便听听 / 分类货架)。
 *
 * ⭐ 随机都在服务端算 (/browse/album/random、/browse/song/random), ⛔ 前端不把全库拉下来自己挑。
 */
import { ChannelArea } from "@/components/shell/ChannelArea";
import Link from "next/link";
import { Play, Shuffle } from "lucide-react";
import { useTranslations } from "next-intl";
import { listAlbumArtists, randomAlbums, randomSongs } from "@/api/v2/generated/browse/browse";
import { getTodayPick } from "@/api/v2/generated/me/me";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { ArtistSummary, MediaCard } from "@/api/v2/generated/model";
import { DeskCover, SectionFailure, Shelf, useSection } from "@/components/desk";
import { usePlayerStore } from "@/store/playerStore";
import { TwoRowGrid } from "@/components/video/TwoRowGrid";
import { songsToTracks } from "./songTrack";

/**
 * 分类货架的分类。
 * ⚠️ 这是前端写死的业务取值 —— 契约 (/browse/album/random) 明文写着
 *   「category 目前只有 流行 / 古风 两个值, ⛔ 不必为"更多分类"做设计」, 所以这里可以写死。
 *   库里真的多出分类时, 该做的是请后端补一个分类枚举端点, ⛔ 不是在这里继续加字面量。
 */
const CATEGORIES = ["流行", "古风"] as const;

export function MusicHome() {
  const t = useTranslations("music.home");
  return (
    <>
    <ChannelArea domain="music" />
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-10 px-4 py-6 min-[900px]:px-8">
      <div className="flex flex-col gap-6 min-[900px]:flex-row min-[900px]:items-stretch">
        <TodayAlbum />
        <div className="flex flex-col justify-center gap-3 min-[900px]:w-64">
          <ShuffleButton />
          <div className="flex gap-4 text-more">
            <Link href="/music/albums" className="text-accent-text hover:underline">
              {t("allAlbums")}
            </Link>
            <Link href="/music/songs" className="text-accent-text hover:underline">
              {t("allSongs")}
            </Link>
          </div>
        </div>
      </div>
      <ArtistRow />
      {CATEGORIES.map((c) => (
        <CategoryShelf key={c} category={c} />
      ))}
    </div>
    </>
  );
}

/** 今天听 —— /me/today 的专辑那一格; 确定性挑选 (用户 + JST 当天), 所以写"明天换" */
function TodayAlbum() {
  const t = useTranslations("music.home");
  const playQueue = usePlayerStore((s) => s.playQueue);
  const { state } = useSection(async () => (await getTodayPick())?.album ?? null);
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
          <span className="rounded-full border-[0.5px] border-accent px-2.5 py-0.5 text-caption font-semibold text-accent-text">
            {t("today")}
          </span>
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

/** 随便听听 —— 每次点都换一批 (服务端随机), 直接成播放队列 */
function ShuffleButton() {
  const t = useTranslations("music.home");
  const playQueue = usePlayerStore((s) => s.playQueue);
  async function shuffle() {
    const page = await randomSongs({ limit: 30 });
    playQueue(songsToTracks(page?.items ?? []));
  }
  return (
    <button
      type="button"
      onClick={shuffle}
      className="inline-flex items-center justify-center gap-2 rounded-full bg-cta-fill px-5 py-3 text-row-title font-semibold text-cta-ink"
    >
      <Shuffle className="size-4" />
      {t("shuffle")}
    </button>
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

/** 分类货架 —— 服务端随机, 每次打开都不一样 */
function CategoryShelf({ category }: { category: string }) {
  const { state, reload } = useSection(async () => (await randomAlbums({ category, limit: 24 }))?.items ?? []);
  return (
    <section className="flex flex-col gap-4">
      <h2 className="font-serif text-section font-extrabold text-ink">{category}</h2>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : (
        <TwoRowGrid items={state.status === "loaded" ? state.data : null} skeletonType="album" />
      )}
    </section>
  );
}
