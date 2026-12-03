"use client";

/**
 * 歌曲行列表 —— 音乐页、全部歌曲、歌手页、搜索结果共用。
 *
 *   1  [▢] 揽仙歌           许嵩            寻宝游戏        4:15
 *
 * ⭐ 点一行, 就以【这一列】为队列从那首开始放; 正在放的那首用强调色 ("正在进行")。
 * ⭐ 整行可点 (曲名按钮铺满整行), 专辑名单独是链接 (去出处的第一张, 契约: 客户端显示第一个即可)。
 * ⚠️ 歌手是署名串 (可能是「许嵩 & 黄龄」), ⛔ 不做成去歌手页的链接 —— 跳转要用主歌手本名, 列表里没有。
 */
import Link from "next/link";
import type { MediaCard } from "@/api/v2/generated/model";
import { DeskCover, SIZES } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { currentTrack, usePlayerStore } from "@/store/playerStore";
import { useTranslations } from "next-intl";
import { songsToTracks } from "./songTrack";
import { clock } from "./clock";
import s from "./Songs.module.css";

/**
 * @param showDate 曲名下面加发行日 (「最新发布」顺序下用: 日期是读懂顺序的依据);
 *   歌曲的日期借自所在专辑里最早那张, 只知到年 / 月的原样显示, 没有的写「日期未知」
 * @param two 宽屏排成两栏 (先往下再往右)
 */
export function SongRows({ songs, showDate = false, two = false }: { songs: MediaCard[]; showDate?: boolean; two?: boolean }) {
  const tb = useTranslations("browse");
  const playQueue = usePlayerStore((st) => st.playQueue);
  const nowKey = usePlayerStore((st) => currentTrack(st)?.key);
  const tracks = songsToTracks(songs);
  return (
    <ol className={cn(s.songs, two && s.two)}>
      {songs.map((song, i) => {
        const key = `song-${song.mediaId}`;
        const idx = tracks.findIndex((tr) => tr.key === key);
        const album = song.albums?.[0];
        return (
          <li key={key} className={cn(s.row, idx < 0 && s.off)} aria-current={nowKey === key ? "true" : undefined}>
            <span className={s.n}>{i + 1}</span>
            <span className={s.cv}>
              <DeskCover url={song.coverUrl} aspect={1} alt="" sizes={SIZES.thumb} />
            </span>
            <span className={s.tx}>
              <button type="button" className={s.play} disabled={idx < 0} onClick={() => playQueue(tracks, idx)}>
                {song.title}
              </button>
              {showDate && <span className={s.sub}>{song.releaseDate ?? tb("dateUnknown")}</span>}
              {song.artist && <span className={cn(s.sub, s.narrow)}>{song.artist}</span>}
            </span>
            <span className={cn(s.sub, s.wide)}>{song.artist}</span>
            <span className={cn(s.sub, s.wide)}>
              {album && (
                <Link href={`/music/album/${album.mediaId}`} className={s.al}>
                  {album.title}
                </Link>
              )}
            </span>
            <span className={s.du}>{song.durationSeconds ? clock(song.durationSeconds) : ""}</span>
          </li>
        );
      })}
    </ol>
  );
}
