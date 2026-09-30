"use client";

/**
 * 全部歌曲 (/music/songs) —— 按歌去重的完整清单, 滚到底自动加载。
 *
 * ⭐ 去重是后端做的 (契约: 同一首歌收在多张专辑里也只出现一次, ⛔ 去重不放客户端)。
 * ⭐ 点哪首, 就以【已加载的这些歌】为队列从那首开始放 ——
 *   ⛔ 不为了"队列完整"把剩下的页全翻完: 那是把全库拉下来, 小前端禁止。
 */
import { useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import { listSongs } from "@/api/v2/generated/browse/browse";
import { DeskCover, SectionEmpty, SectionFailure, useInfiniteCards } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { currentTrack, usePlayerStore } from "@/store/playerStore";
import { PageHeader } from "@/components/shell/PageHeader";
import { songsToTracks } from "./songTrack";

export function SongList() {
  const t = useTranslations("music.songs");
  const { items, status, fetchNext } = useInfiniteCards((cursor) => listSongs({ limit: 50, cursor }));
  const playQueue = usePlayerStore((s) => s.playQueue);
  const nowKey = usePlayerStore((s) => currentTrack(s)?.key);
  const sentinel = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "600px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);

  const tracks = songsToTracks(items);
  return (
    <>
      <PageHeader title={t("title")} />
      <div className="mx-auto w-full max-w-[1100px] px-4 py-4 min-[900px]:px-8">
        {status === "failed" && items.length === 0 && <SectionFailure onRetry={fetchNext} />}
        {status === "done" && items.length === 0 && <SectionEmpty>{t("empty")}</SectionEmpty>}
        <ol className="flex flex-col">
          {items.map((song) => {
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
                    "grid w-full grid-cols-[2.75rem_1fr_auto] items-center gap-3 border-b-[0.5px] border-hairline px-2 py-2 text-left hover:bg-sunken disabled:opacity-50",
                    playing && "bg-accent-soft",
                  )}
                >
                  <DeskCover url={song.coverUrl} aspect={1} alt="" />
                  <span className="flex min-w-0 flex-col">
                    <span className={cn("truncate text-row-title", playing ? "font-semibold text-accent-text" : "text-ink")}>
                      {song.title}
                    </span>
                    <span className="truncate text-card-sub text-faint">
                      {[song.artist, song.albums?.[0]?.title].filter(Boolean).join(" · ")}
                    </span>
                  </span>
                  <span className="font-mono text-numeric text-faint">{clock(song.durationSeconds)}</span>
                </button>
              </li>
            );
          })}
        </ol>
        <div ref={sentinel} aria-hidden className="h-px" />
        {status === "loading" && <p className="py-6 text-center text-caption text-muted">{t("loadingMore")}</p>}
        {status === "failed" && items.length > 0 && <SectionFailure onRetry={fetchNext} />}
      </div>
    </>
  );
}

function clock(sec?: number): string {
  if (!sec || sec <= 0) return "";
  return `${Math.floor(sec / 60)}:${String(Math.floor(sec % 60)).padStart(2, "0")}`;
}
