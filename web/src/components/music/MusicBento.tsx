"use client";

/**
 * 音乐方块组 —— 首页与音乐页共用: 随便听听 · 今日一专 · 歌手。
 * ⭐ 音乐页下面单独有一排歌手, 所以那里不要歌手块 (withArtists={false}): 两块铺满一行 (7 : 5)。
 *
 * ⭐ 随便听听: 服务端随机 30 首 (每张卡自带播放地址, 一次请求就成队列); 大的那首点一下就开始放,
 *   下面几首点哪首从哪首放; 「换一批」重新取。背景是第一首的封面氛围光。
 * ⭐ 今日一专: /browse/today 的专辑格 (登录用户按人挑, 访客按日期挑 —— 后端的事)。
 * ⭐ 歌手: 后端已按专辑数排好, 取前 12 位; 圆头像 (人) 与方封面 (专辑) 一眼分开。
 */
import Link from "next/link";
import { useState } from "react";
import { Play, Shuffle } from "lucide-react";
import { useTranslations } from "next-intl";
import { getToday, randomSongs } from "@/api/v2/generated/browse/browse";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaCard } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, DeskCover, SIZES, SectionFailure, imageAttrs, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { currentTrack, usePlayerStore } from "@/store/playerStore";
import { useAuthStore } from "@/store/authStore";
import { toast } from "@/store/toastStore";
import { songsToTracks } from "./songTrack";
import { clock } from "./clock";
import { albumTracks } from "./albumTracks";
import { useArtists } from "./useArtists";
import s from "./MusicBento.module.css";

export function MusicBento({ withArtists = true }: { withArtists?: boolean }) {
  return (
    <div className={cn(s.bento, !withArtists && s.pair)}>
      <Shuffler />
      <TodayAlbum />
      {withArtists && <Artists />}
    </div>
  );
}

function Shuffler() {
  const t = useTranslations("music.home");
  const playQueue = usePlayerStore((st) => st.playQueue);
  const nowKey = usePlayerStore((st) => currentTrack(st)?.key);
  const [round, setRound] = useState(0);
  const { state, reload } = useSection(async () => (await randomSongs({ limit: 30 }))?.items ?? [], round);
  if (state.status === "loading") return <BlockSkeleton height={330} className={s.mix} />;
  if (state.status === "failed")
    return (
      <div className={s.mix} style={{ padding: 0, background: "none" }}>
        <SectionFailure onRetry={reload} />
      </div>
    );
  const songs = state.data;
  const tracks = songsToTracks(songs);
  const first = songs[0];
  if (!first) return null;
  const play = (song: MediaCard) => {
    const i = tracks.findIndex((tr) => tr.key === `song-${song.mediaId}`);
    if (i >= 0) playQueue(tracks, i);
  };
  return (
    <section className={`${s.tile} ${s.mix}`}>
      {first.coverUrl && <img {...imageAttrs(first.coverUrl, SIZES.thumb)} alt="" aria-hidden className={s.mixAmb} />}
      <h3>
        {t("shuffle")}
        <button type="button" className={s.reshuffle} onClick={() => setRound((r) => r + 1)}>
          <Shuffle aria-hidden />
          {t("reshuffle")}
        </button>
      </h3>
      <div className={s.cur}>
        <DeskCover url={first.coverUrl} aspect={1} alt={first.title} sizes={SIZES.thumb} />
        <div style={{ minWidth: 0 }}>
          <div className={s.ti}>{first.title}</div>
          <div className={s.ar}>{first.artist}</div>
        </div>
        <button type="button" className={s.big} onClick={() => play(first)} aria-label={t("playAll")}>
          <Play fill="currentColor" strokeWidth={0} />
        </button>
      </div>
      <ol className={s.list}>
        {songs.slice(1, 5).map((song, i) => (
          <li key={song.mediaId}>
            <button type="button" onClick={() => play(song)} aria-current={nowKey === `song-${song.mediaId}` ? "true" : undefined}>
              <span className={s.n}>{i + 2}</span>
              <span className={s.x}>
                {song.title}
                <small>{song.artist}</small>
              </span>
              <span className={s.d}>{song.durationSeconds ? clock(song.durationSeconds) : ""}</span>
            </button>
          </li>
        ))}
      </ol>
    </section>
  );
}

function TodayAlbum() {
  const t = useTranslations("music.home");
  const tk = useTranslations("music.album.types");
  const playQueue = usePlayerStore((st) => st.playQueue);
  const authed = useAuthStore((st) => st.isAuthenticated);
  const { state } = useSection(async () => (await getToday())?.album ?? null, authed ? 1 : 0);
  if (state.status === "loading") return <BlockSkeleton height={330} className={s.today} />;
  if (state.status !== "loaded" || !state.data) return null;
  const album = state.data;
  async function playAlbum() {
    try {
      playQueue(albumTracks(await getMediaDetail("album", album.mediaId)));
    } catch {
      toast(t("playFailed"));
    }
  }
  const meta = [album.artist, album.albumType ? tk(album.albumType) : null, album.year ? String(album.year) : null].filter(Boolean).join(" · ");
  return (
    <section className={`${s.tile} ${s.today}`}>
      <Link href={`/music/album/${album.mediaId}`}>
        <DeskCover url={album.coverUrl} aspect={1} alt={album.title} sizes={TODAY_SIZES} />
      </Link>
      <div>
        <h3>{t("today")}</h3>
        <div className={s.ti}>{album.title}</div>
        <div className={s.ar}>{meta}</div>
        <div className={s.acts}>
          <Button variant="pri" size="sm" onClick={playAlbum}>
            <Play fill="currentColor" strokeWidth={0} />
            {t("play")}
          </Button>
        </div>
      </div>
    </section>
  );
}

function Artists() {
  const t = useTranslations("music.home");
  const { state, reload } = useArtists();
  if (state.status === "loading") return <BlockSkeleton height={330} className={s.artists} />;
  if (state.status === "failed")
    return (
      <div className={s.artists}>
        <SectionFailure onRetry={reload} />
      </div>
    );
  return (
    <section className={`${s.tile} ${s.artists}`}>
      <h3>{state.data.total !== undefined ? t("artistsN", { n: state.data.total }) : t("artists")}</h3>
      <div className={s.faces}>
        {state.data.items.slice(0, 12).map((a) => (
          <Link key={a.name} href={`/music/artist/${encodeURIComponent(a.name)}`}>
            <DeskCover url={a.coverUrl} aspect={1} alt={a.name} sizes={SIZES.thumb} />
            <span>{a.name}</span>
            <small>{t("albumCount", { n: a.albumCount })}</small>
          </Link>
        ))}
      </div>
    </section>
  );
}

/** 今日一专的封面: 宽屏约 220px, 窄屏整行宽 */
const TODAY_SIZES = "(max-width: 820px) 90vw, 240px";
