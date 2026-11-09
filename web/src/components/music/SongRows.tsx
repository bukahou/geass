"use client";

/**
 * 歌曲行列表 —— 首页「随便听听」与「全部歌曲」共用。
 *
 *   1  [▢] 揽仙歌                      4:15
 *         许嵩 · 寻宝游戏
 *
 * ⭐ 点哪首, 就以【这一列】为队列从那首开始放; 正在放的那首琥珀。
 */
import type { MediaCard } from "@/api/v2/generated/model";
import { DeskCover } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { currentTrack, usePlayerStore } from "@/store/playerStore";
import { useTranslations } from "next-intl";
import { songsToTracks } from "./songTrack";
import { clock } from "./clock";

/**
 * @param showDate 每行第二行最前面加发行日 (「最新发布」顺序下用: 日期是读懂顺序的依据);
 *   歌曲的日期借自所在专辑里最早那张, 只知到年 / 月的原样显示, 没有的写「日期未知」
 */
export function SongRows({ songs, showDate = false }: { songs: MediaCard[]; showDate?: boolean }) {
  const tb = useTranslations("browse");
  const playQueue = usePlayerStore((s) => s.playQueue);
  const nowKey = usePlayerStore((s) => currentTrack(s)?.key);
  const tracks = songsToTracks(songs);
  return (
    <ol className="flex flex-col">
      {songs.map((song, i) => {
        const key = `song-${song.mediaId}`;
        const idx = tracks.findIndex((tr) => tr.key === key);
        const playing = nowKey === key;
        return (
          <li key={key}>
            <button
              type="button"
              disabled={idx < 0}
              onClick={() => playQueue(tracks, idx)}
              aria-current={playing ? "true" : undefined}
              className={cn(
                "grid w-full grid-cols-[1.5rem_3rem_1fr_auto] items-center gap-3 rounded-[10px] px-2 py-2 text-left hover:bg-sunken disabled:opacity-50",
                playing && "bg-accent-soft",
              )}
            >
              <span className={cn("text-right font-mono text-numeric", playing ? "text-accent-text" : "text-faint")}>{i + 1}</span>
              <DeskCover url={song.coverUrl} aspect={1} alt="" />
              <span className="flex min-w-0 flex-col gap-0.5">
                <span className={cn("truncate text-row-title", playing ? "font-semibold text-accent-text" : "text-ink")}>{song.title}</span>
                <span className="truncate text-card-sub text-faint">
                  {[showDate ? (song.releaseDate ?? tb("dateUnknown")) : null, song.artist, song.albums?.map((a) => a.title).join(" / ")]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </span>
              <span className="font-mono text-numeric text-faint">{song.durationSeconds ? clock(song.durationSeconds) : ""}</span>
            </button>
          </li>
        );
      })}
    </ol>
  );
}
