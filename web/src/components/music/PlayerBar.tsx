"use client";

/**
 * 全局播放条 —— 挂在外壳上, 切换页面不中断。
 *
 *   [封面] 曲名 / 歌手     ⏮ ▶ ⏭     0:42 ━━━━━━○──── 4:15     [词] [✕]
 *
 * ⭐ 接入 Media Session: 系统的媒体键、锁屏、通知栏都能显示曲名并控制播放 ——
 *   这是网页相对 App 的现成优势, 几行就有。
 * ⭐ 当前播放的状态用琥珀 (进度条): "正在进行"的事, iOS 同款纪律。
 * ⚠️ 布局: 手机上叠在底栏之上 (bottom-14), 宽屏贴底。
 */
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Pause, Play, SkipBack, SkipForward, X, ListMusic } from "lucide-react";
import { useTranslations } from "next-intl";
import { currentTrack, usePlayerStore } from "@/store/playerStore";
import { DeskCover } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { LyricsPanel } from "./LyricsPanel";

export function PlayerBar() {
  const t = useTranslations("music.player");
  const track = usePlayerStore(currentTrack);
  const playing = usePlayerStore((s) => s.playing);
  const { toggle, next, prev, stop, setPlaying } = usePlayerStore.getState();
  const audio = useRef<HTMLAudioElement>(null);
  const [time, setTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [showLyrics, setShowLyrics] = useState(false);

  // 换曲: 换 src 并从头放
  useEffect(() => {
    const el = audio.current;
    if (!el || !track) return;
    el.src = track.src;
    setTime(0);
    setDuration(track.durationSeconds ?? 0);
    if (usePlayerStore.getState().playing) el.play().catch(() => setPlaying(false));
  }, [track?.key, track?.src, setPlaying]); // eslint-disable-line react-hooks/exhaustive-deps

  // 播放 / 暂停跟着 store 走
  useEffect(() => {
    const el = audio.current;
    if (!el || !track) return;
    if (playing && el.paused) el.play().catch(() => setPlaying(false));
    if (!playing && !el.paused) el.pause();
  }, [playing, track, setPlaying]);

  // Media Session: 系统媒体控制
  useEffect(() => {
    if (!track || typeof navigator === "undefined" || !("mediaSession" in navigator)) return;
    navigator.mediaSession.metadata = new MediaMetadata({
      title: track.title,
      artist: track.artist ?? "",
      artwork: track.coverUrl ? [{ src: track.coverUrl, sizes: "512x512" }] : [],
    });
    navigator.mediaSession.setActionHandler("play", () => setPlaying(true));
    navigator.mediaSession.setActionHandler("pause", () => setPlaying(false));
    navigator.mediaSession.setActionHandler("nexttrack", next);
    navigator.mediaSession.setActionHandler("previoustrack", prev);
  }, [track, next, prev, setPlaying]);

  if (!track) return <audio ref={audio} hidden />;

  const seek = (v: number) => {
    if (audio.current) audio.current.currentTime = v;
    setTime(v);
  };

  return (
    <>
      <audio
        ref={audio}
        preload="metadata"
        onTimeUpdate={(e) => setTime(e.currentTarget.currentTime)}
        onLoadedMetadata={(e) => Number.isFinite(e.currentTarget.duration) && setDuration(e.currentTarget.duration)}
        onEnded={next}
        onPause={() => setPlaying(false)}
        onPlay={() => setPlaying(true)}
        hidden
      />
      {showLyrics && track.lyrics && <LyricsPanel lyrics={track.lyrics} time={time} onClose={() => setShowLyrics(false)} />}
      <div
        role="region"
        aria-label={t("label")}
        className="fixed inset-x-0 bottom-[calc(3.5rem+env(safe-area-inset-bottom))] z-30 border-t-[0.5px] border-line bg-raised/95 backdrop-blur min-[600px]:bottom-0"
      >
        {/* 细进度条 (手机上唯一的进度指示; 宽屏在中间还有一条可拖的) */}
        <div className="h-[2px] bg-sunken min-[900px]:hidden">
          <div className="h-full bg-accent" style={{ width: duration ? `${(time / duration) * 100}%` : "0%" }} />
        </div>
        <div className="mx-auto flex h-16 max-w-[1600px] items-center gap-3 px-4 min-[900px]:px-8">
          <Link href={track.albumId ? `/music/album/${track.albumId}` : "/music"} className="flex min-w-0 flex-1 items-center gap-3 min-[900px]:max-w-72">
            <div className="w-11 shrink-0">
              <DeskCover url={track.coverUrl} aspect={1} alt="" />
            </div>
            <div className="flex min-w-0 flex-col">
              <span className="truncate text-row-title font-semibold text-ink">{track.title}</span>
              {track.artist && <span className="truncate text-card-sub text-faint">{track.artist}</span>}
            </div>
          </Link>

          <div className="flex items-center gap-1">
            <IconButton label={t("prev")} onClick={prev}>
              <SkipBack className="size-4 fill-current" />
            </IconButton>
            <button
              type="button"
              onClick={toggle}
              aria-label={playing ? t("pause") : t("play")}
              className="flex size-10 items-center justify-center rounded-full bg-cta-fill text-cta-ink"
            >
              {playing ? <Pause className="size-4 fill-current" /> : <Play className="size-4 translate-x-px fill-current" />}
            </button>
            <IconButton label={t("next")} onClick={next}>
              <SkipForward className="size-4 fill-current" />
            </IconButton>
          </div>

          <div className="hidden flex-1 items-center gap-2 min-[900px]:flex">
            <span className="w-10 text-right font-mono text-numeric text-faint">{clock(time)}</span>
            <input
              type="range"
              min={0}
              max={duration || 0}
              step={1}
              value={Math.min(time, duration || 0)}
              onChange={(e) => seek(Number(e.target.value))}
              aria-label={t("seek")}
              className="h-1 flex-1 cursor-pointer accent-[var(--accent)]"
            />
            <span className="w-10 font-mono text-numeric text-faint">{clock(duration)}</span>
          </div>

          <div className="flex items-center gap-1">
            {track.lyrics && (
              <IconButton label={t("lyrics")} onClick={() => setShowLyrics((v) => !v)} active={showLyrics}>
                <ListMusic className="size-4" />
              </IconButton>
            )}
            <IconButton label={t("close")} onClick={stop}>
              <X className="size-4" />
            </IconButton>
          </div>
        </div>
      </div>
    </>
  );
}

function IconButton({ label, onClick, active, children }: { label: string; onClick: () => void; active?: boolean; children: React.ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      aria-pressed={active}
      className={cn("rounded-full p-2 hover:bg-sunken", active ? "text-accent-text" : "text-muted hover:text-ink")}
    >
      {children}
    </button>
  );
}

/** 秒 → "4:15" */
function clock(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return "0:00";
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return `${m}:${String(s).padStart(2, "0")}`;
}
