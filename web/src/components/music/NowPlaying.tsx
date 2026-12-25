"use client";

/**
 * 全屏「正在播放」—— 点播放条的封面 / 曲名展开。
 *
 *   ┌────────────────────────────────────────────────┐
 *   │  [大封面]              [歌词] [播放列表 12]      │
 *   │  曲名                    …上上一句 (小/暗/糊)    │
 *   │  歌手 · 专辑            ▌当前一句 (放大, 逐字填充)│
 *   │  0:42 ━━━○── 4:15        下一句                 │
 *   │   ⏮  ▶  ⏭                …                      │
 *   └────────────────────────────────────────────────┘
 *
 * ⭐ 歌词三段式: 放大镜 (按离当前行的距离分 5 级, 样式全在 CSS 的 [data-d]) / 逐字填充 / 上下渐隐。
 * ⭐ 逐字填充用 requestAnimationFrame 直接读 <audio>.currentTime: 播放时钟一秒只更新 4 次, 填充会一顿一顿的。
 *   填充只改当前行的 --p, ⛔ 不走 React 状态 (一秒 60 次重渲染整页歌词)。
 * ⚠️ 用户手动滚歌词后 4 秒内不自动回中, 之后回到当前行; 点哪句跳到哪句。
 * ⚠️ 歌词来源: 曲目自带或按 songId 取 (见 useLyrics)。没有时间轴的整篇静态显示, ⛔ 不假装能滚。
 * ⭐ 音声 (B6): 页签「简介」代替「歌词」; 背景用主视觉同色渐变 (没有封面可模糊); 副标题「音声 · 作者 · 作品页」。
 *   播放键右边是当前这一集的「我的评分」, 与作品页同一份; 私密区之外不显示 (见 voiceMask.ts)。
 */
import { SIZES, imageAttrs, smoothOrInstant } from "@/components/desk";
import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ChevronDown, Pause, Play, SkipBack, SkipForward } from "lucide-react";
import { useTranslations } from "next-intl";
import { currentTrack, getAudioElement, usePlayClock, usePlayerStore, type Track } from "@/store/playerStore";
import { activeLine, parseLrc, type LyricLine } from "./lrc";
import { useLyrics } from "./useLyrics";
import { MyRating } from "@/components/rating/MyRating";
import { isVoice, useVoiceMasked } from "./voiceMask";
import { clock } from "./clock";
import { VoiceArt, voiceHue } from "@/components/voice/VoiceArt";
import { cn } from "@/components/desk/cn";
import s from "./NowPlaying.module.css";

type View = "lyrics" | "queue";

/** 大封面的显示宽度 (见 NowPlaying.module.css 的 .cover) */
const COVER_SIZES = "(max-width: 820px) 62vw, 440px";

export function NowPlaying({ onClose }: { onClose: () => void }) {
  const t = useTranslations("music.player");
  const track = usePlayerStore(currentTrack);
  const playing = usePlayerStore((st) => st.playing);
  const queue = usePlayerStore((st) => st.queue);
  const index = usePlayerStore((st) => st.index);
  const { toggle, next, prev, jumpTo } = usePlayerStore.getState();
  const { time, duration } = usePlayClock();
  const tv = useTranslations("voice");
  const voiceMasked = useVoiceMasked();
  const [view, setView] = useState<View>("lyrics");

  // Esc 收起; 打开期间锁住页面滚动
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    document.addEventListener("keydown", onKey);
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prevOverflow;
    };
  }, [onClose]);

  if (!track) return null;
  const voice = track.kind === "voice" && track.voiceId ? track.voiceId : null;
  // 私密区之外打开: 音声只显示「音声」, 标题 / 系列 / 简介 / 队列里的音声标题都藏起来 (voiceMask.ts)
  const masked = !!voice && voiceMasked;
  const titleOf = (q: Track) => (voiceMasked && isVoice(q) ? tv("label") : q.title);
  const seek = (v: number) => {
    const el = getAudioElement();
    if (el) el.currentTime = v;
  };

  return createPortal(
    <div className={s.np} role="dialog" aria-modal="true" aria-label={t("nowPlaying")}>
      {voice ? (
        <div className={cn(s.bg, s.voiceBg)} style={{ "--h": voiceHue(voice) } as React.CSSProperties} />
      ) : (
        track.coverUrl && <img {...imageAttrs(track.coverUrl, SIZES.thumb)} alt="" aria-hidden className={s.bg} />
      )}
      <button type="button" className={s.close} onClick={onClose} aria-label={t("collapse")}>
        <ChevronDown />
      </button>
      <div className={s.inner}>
        <section className={s.left}>
          <div className={cn(s.cover, playing && s.coverOn)}>
            {voice ? (
              <VoiceArt id={voice} title={masked ? undefined : track.title} series={masked ? undefined : track.series} big />
            ) : track.coverUrl ? (
              <img {...imageAttrs(track.coverUrl, COVER_SIZES)} alt="" />
            ) : (
              <span className={s.ph}>{track.title}</span>
            )}
          </div>
          <h2>{titleOf(track)}</h2>
          <div className={s.sub}>
            {voice ? (
              <>
                {[tv("label"), masked ? null : track.artist].filter(Boolean).join(" · ")}
                {" · "}
                <Link href={`/private/voice/${voice}`} onClick={onClose}>
                  {tv("workPage")}
                </Link>
              </>
            ) : (
              track.artist
            )}
            {track.albumId && (
              <>
                {track.artist && " · "}
                <Link href={`/music/album/${track.albumId}`} onClick={onClose}>
                  {track.albumTitle || t("album")}
                </Link>
              </>
            )}
          </div>
          <div className={s.prog}>
            <span>{clock(time)}</span>
            <input
              type="range"
              min={0}
              max={duration || 0}
              step={1}
              value={Math.min(time, duration || 0)}
              onChange={(e) => seek(Number(e.target.value))}
              aria-label={t("seek")}
            />
            <span>{duration ? clock(duration) : "--:--"}</span>
          </div>
          <div className={cn(s.ctrlRow, voice && !masked && s.withRating)}>
            <div className={s.ctrl}>
              <button type="button" onClick={prev} aria-label={t("prev")}>
                <SkipBack fill="currentColor" />
              </button>
              <button type="button" className={s.play} onClick={toggle} aria-label={playing ? t("pause") : t("play")}>
                {playing ? <Pause fill="currentColor" /> : <Play fill="currentColor" style={{ marginLeft: 3 }} />}
              </button>
              <button type="button" onClick={next} aria-label={t("next")}>
                <SkipForward fill="currentColor" />
              </button>
            </div>
            {voice && !masked && <MyRating key={voice} mediaType="voice" mediaId={voice} beside />}
          </div>
        </section>

        <section className={s.right}>
          <div className={s.tabs}>
            <button type="button" aria-pressed={view === "lyrics"} onClick={() => setView("lyrics")}>
              {voice ? tv("intro") : t("lyrics")}
            </button>
            <button type="button" aria-pressed={view === "queue"} onClick={() => setView("queue")}>
              {t("queue")} <span className={s.n}>{queue.length}</span>
            </button>
          </div>
          {view === "lyrics" ? (
            voice ? (
              <div className={cn(s.lyrics, s.static)}>
                {masked ? (
                  <p className={s.none}>{tv("introInPrivate")}</p>
                ) : track.description ? (
                  <p className={s.voiceDesc}>{track.description}</p>
                ) : (
                  <p className={s.none}>{tv("noIntro")}</p>
                )}
              </div>
            ) : (
              <Lyrics key={track.key} time={time} />
            )
          ) : (
            <div className={s.queue}>
              {queue.map((q, i) => (
                <button type="button" key={`${q.key}-${i}`} aria-current={i === index} onClick={() => jumpTo(i)}>
                  <span className={s.no}>{i + 1}</span>
                  <span className={s.qt}>
                    <b>{titleOf(q)}</b>
                    {q.artist && !(voiceMasked && isVoice(q)) && <span>{q.artist}</span>}
                  </span>
                  <span className={s.qm}>{q.durationSeconds ? clock(q.durationSeconds) : ""}</span>
                </button>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>,
    document.body,
  );
}

function Lyrics({ time }: { time: number }) {
  const t = useTranslations("music.player");
  const track = usePlayerStore(currentTrack);
  const { lyrics, loading } = useLyrics(track);
  const { lines, timed } = useMemo(() => parseLrc(lyrics), [lyrics]);
  const current = timed ? activeLine(lines, time) : -1;
  const box = useRef<HTMLDivElement>(null);
  const userScrollUntil = useRef(0);

  // 当前行滚到中间; 离得太远 (刚展开 / 刚跳转) 直接对齐, 否则平滑滚过去
  const center = (force: boolean) => {
    const el = box.current;
    const row = el?.querySelector<HTMLElement>('[data-d="0"]');
    if (!el || !row || (!force && Date.now() < userScrollUntil.current)) return;
    const top = row.offsetTop - el.clientHeight / 2 + row.clientHeight / 2;
    el.scrollTo({ top, behavior: force || Math.abs(el.scrollTop - top) > el.clientHeight ? "auto" : smoothOrInstant() });
  };
  useEffect(() => center(false), [current]);
  useEffect(() => center(true), [lines]);
  // 手动滚动的 4 秒到期后回到当前行
  useEffect(() => {
    const id = window.setInterval(() => {
      if (userScrollUntil.current && Date.now() >= userScrollUntil.current) {
        userScrollUntil.current = 0;
        center(false);
      }
    }, 500);
    return () => window.clearInterval(id);
  }, []);

  // 逐字填充: 每帧按本行与下一行的时间算进度, 只写当前行的 --p
  useEffect(() => {
    if (!timed) return;
    let raf = 0;
    const loop = () => {
      const row = box.current?.querySelector<HTMLElement>('[data-d="0"]');
      const audio = getAudioElement();
      if (row && audio) {
        const i = Number(row.dataset.i);
        const t0 = lines[i].time ?? 0;
        const t1 = lines[i + 1]?.time ?? (Number.isFinite(audio.duration) ? audio.duration : t0 + 4);
        const pct = Math.max(0, Math.min(1, (audio.currentTime - t0) / Math.max(0.3, t1 - t0)));
        row.style.setProperty("--p", `${(pct * 100).toFixed(1)}%`);
      }
      raf = requestAnimationFrame(loop);
    };
    raf = requestAnimationFrame(loop);
    return () => cancelAnimationFrame(raf);
  }, [timed, lines]);

  if (loading) return <div className={cn(s.lyrics, s.static)} />;
  if (!lines.length)
    return (
      <div className={cn(s.lyrics, s.static)}>
        <p className={s.none}>{t("noLyrics")}</p>
      </div>
    );
  if (!timed)
    return (
      <div className={cn(s.lyrics, s.static)}>
        <p className={s.none}>{t("untimedLyrics")}</p>
        {lines.map((l, i) => (
          <p key={i}>{l.text}</p>
        ))}
      </div>
    );

  const markScroll = () => (userScrollUntil.current = Date.now() + 4000);
  return (
    <div ref={box} className={cn(s.lyrics, s.timed)} onWheel={markScroll} onTouchMove={markScroll}>
      {lines.map((l: LyricLine, i) => (
        <p
          key={i}
          data-i={i}
          data-d={current < 0 ? 4 : Math.min(4, Math.abs(i - current))}
          onClick={() => {
            const audio = getAudioElement();
            if (!audio || l.time === null) return;
            userScrollUntil.current = 0;
            audio.currentTime = l.time;
            usePlayerStore.getState().setPlaying(true);
          }}
        >
          {l.text}
        </p>
      ))}
    </div>
  );
}
