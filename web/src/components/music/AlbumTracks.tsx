"use client";

/**
 * 专辑页的曲目 + 歌词: 曲目在左, 歌词在右且等高 (歌词区自己滚动); 不超过 3 首时歌词放到曲目下面铺三栏。
 *
 * ⭐ 点哪首: 从那首开始放, 右边换成那首的歌词。正在放的是这张专辑里的歌时 (含自动放到下一首), 歌词跟着它走。
 * ⭐ 有歌词的曲目标「词」。歌词来自专辑详情 (曲目自带 LRC), 这里只排成文字, 时间轴去掉 ——
 *   跟着播放滚动、点句跳转在全屏「正在播放」里 (见 NowPlaying)。
 */
import { useMemo, useState } from "react";
import { useTranslations } from "next-intl";
import type { Episode } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { formatDuration } from "@/components/work/format";
import { currentTrack, usePlayerStore, type Track } from "@/store/playerStore";
import { parseLrc } from "./lrc";
import { clock } from "./clock";
import s from "./AlbumTracks.module.css";

/** 歌词放到曲目下面的门槛 (曲目太少时右边一栏会比曲目高出一大截) */
const FEW = 3;

export function AlbumTracks({ episodes, tracks, fallbackTitle }: { episodes: Episode[]; tracks: Track[]; fallbackTitle: string }) {
  const t = useTranslations("music.album");
  const tw = useTranslations("work");
  const playQueue = usePlayerStore((st) => st.playQueue);
  const nowKey = usePlayerStore((st) => currentTrack(st)?.key);
  const [picked, setPicked] = useState(0);
  const lyrics = useMemo(() => episodes.map((ep) => parseLrc(ep.lyrics ?? "").lines.map((l) => l.text)), [episodes]);
  // 正在放的是这张专辑里的歌: 歌词跟着它 (自动放到下一首时也跟); 否则是最后点过的那首
  const playingIdx = tracks.findIndex((tr) => tr.key === nowKey);
  const sel = playingIdx >= 0 ? playingIdx : picked;

  const total = episodes.reduce((sum, ep) => sum + (ep.durationSeconds ?? 0), 0);
  const few = episodes.length <= FEW;
  const cur = episodes[sel];
  const lines = lyrics[sel] ?? [];
  return (
    <div className={cn(s.body, few && s.few)}>
      <ol className={s.tracks}>
        {episodes.map((ep, i) => (
          <li key={ep.num}>
            <button
              type="button"
              className={cn(s.track, i === sel && s.sel)}
              aria-current={nowKey === tracks[i]?.key ? "true" : undefined}
              onClick={() => {
                setPicked(i);
                playQueue(tracks, i);
              }}
            >
              <span className={s.n}>{String(ep.num).padStart(2, "0")}</span>
              <span className={s.ti}>{ep.title || fallbackTitle}</span>
              <span className={s.tg} title={lyrics[i].length ? t("hasLyrics") : undefined}>
                {lyrics[i].length ? t("lyricsMark") : ""}
              </span>
              <span className={s.du}>{ep.durationSeconds ? clock(ep.durationSeconds) : ""}</span>
            </button>
          </li>
        ))}
        <li className={s.sum}>{[t("trackCount", { n: episodes.length }), formatDuration(total, tw)].filter(Boolean).join(" · ")}</li>
      </ol>
      <aside className={s.ly} aria-label={t("lyrics")}>
        <div className={s.lyH}>
          <span>{t("lyrics")}</span>
          <b>{cur?.title || fallbackTitle}</b>
          {cur?.durationSeconds ? <em>{clock(cur.durationSeconds)}</em> : null}
        </div>
        {lines.length ? (
          <div className={s.lyB} key={sel}>
            {lines.map((line, i) => (
              <p key={i}>{line}</p>
            ))}
          </div>
        ) : (
          <p className={s.none}>{t("noLyrics")}</p>
        )}
      </aside>
    </div>
  );
}
