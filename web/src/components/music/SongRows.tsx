"use client";

/**
 * 歌曲行列表 —— 全部歌曲、搜索结果共用。
 *
 *   1  [▢] 揽仙歌            许嵩 · 寻宝游戏        4:15
 *
 * ⭐ 点哪首, 就以【这一列】为队列从那首开始放; 正在放的那首用强调色 ("正在进行")。
 */
import type { MediaCard } from "@/api/v2/generated/model";
import { DeskCover } from "@/components/desk";
import { currentTrack, usePlayerStore } from "@/store/playerStore";
import { useTranslations } from "next-intl";
import { songsToTracks } from "./songTrack";
import { clock } from "./clock";
import s from "./Music.module.css";

/**
 * @param showDate 第二段最前面加发行日 (「最新发布」顺序下用: 日期是读懂顺序的依据);
 *   歌曲的日期借自所在专辑里最早那张, 只知到年 / 月的原样显示, 没有的写「日期未知」
 */
export function SongRows({ songs, showDate = false }: { songs: MediaCard[]; showDate?: boolean }) {
  const tb = useTranslations("browse");
  const playQueue = usePlayerStore((st) => st.playQueue);
  const nowKey = usePlayerStore((st) => currentTrack(st)?.key);
  const tracks = songsToTracks(songs);
  return (
    <ol className={s.songs}>
      {songs.map((song, i) => {
        const key = `song-${song.mediaId}`;
        const idx = tracks.findIndex((tr) => tr.key === key);
        return (
          <li key={key}>
            <button type="button" className={s.song} disabled={idx < 0} onClick={() => playQueue(tracks, idx)} aria-current={nowKey === key ? "true" : undefined}>
              <span className={s.n}>{i + 1}</span>
              <span className={s.cv}>
                <DeskCover url={song.coverUrl} aspect={1} alt="" />
              </span>
              <span style={{ minWidth: 0 }}>
                <span className={s.ti} style={{ display: "block" }}>
                  {song.title}
                </span>
                {showDate && (
                  <span className={s.sub} style={{ display: "block" }}>
                    {song.releaseDate ?? tb("dateUnknown")}
                  </span>
                )}
              </span>
              <span className={`${s.sub} ${s.ar}`}>{[song.artist, song.albums?.map((a) => a.title).join(" / ")].filter(Boolean).join(" · ")}</span>
              <span className={s.du}>{song.durationSeconds ? clock(song.durationSeconds) : ""}</span>
            </button>
          </li>
        );
      })}
    </ol>
  );
}
