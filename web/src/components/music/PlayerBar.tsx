"use client";

/**
 * 全局播放条 —— 挂在外壳上, 切换页面不中断。放了东西才出现 (底部居中悬浮)。
 *
 *   [封面] 曲名 / 歌手     ⏮ ▶ ⏭     0:42 / 4:15  [词] [✕]
 *   ━━━━━━━━○──────────────  ← 底边一条细线是进度, 可点可拖
 *
 * ⭐ 点封面 / 曲名 / [词] 展开全屏「正在播放」(歌词 + 播放列表, 见 NowPlaying)。
 * ⭐ 接入 Media Session: 系统的媒体键、锁屏、通知栏都能显示曲名并控制播放。
 * ⭐ 进度用强调色: "正在进行"的事。
 *
 * # 音声也走这里 —— 全站只有一个音频播放器
 * - 音声是 HLS (.m3u8): Safari 原生能放, 其余浏览器经 hls.js (按需加载, 只放音乐的人不下载它)
 * - 队列里的音声可能没带地址 (系列卡片不带): 轮到它时才调 track.load() 取, 补回队列
 * - 带 report 的曲目上报播放记录, 音乐不报
 * - 带 startAt 的从该秒开始 (续播); 离结尾不到 5 秒视为已听完, 从头放
 */
import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";
import { ListMusic, Pause, Play, SkipBack, SkipForward, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { currentTrack, setAudioElement, usePlayClock, usePlayerStore } from "@/store/playerStore";
import { DeskCover, SIZES } from "@/components/desk";
import { VoiceArt } from "@/components/voice/VoiceArt";
import { usePlaybackReporter } from "@/components/work/usePlaybackReporter";
import { toast } from "@/store/toastStore";
import { attachStream } from "@/components/work/attachStream";
import { cn } from "@/components/desk/cn";
import { NowPlaying } from "./NowPlaying";
import { isVoice, useVoiceMasked } from "./voiceMask";
import { clock } from "./clock";
import s from "./PlayerBar.module.css";

export function PlayerBar() {
  const t = useTranslations("music.player");
  const track = usePlayerStore(currentTrack);
  const tv = useTranslations("voice");
  // 私密区之外不露音声的标题 / 作者 (voiceMask.ts)
  const voiceMasked = useVoiceMasked();
  const masked = voiceMasked && isVoice(track);
  const playing = usePlayerStore((st) => st.playing);
  const { toggle, next, prev, stop, setPlaying } = usePlayerStore.getState();
  const audio = useRef<HTMLAudioElement>(null);
  const { time, duration } = usePlayClock();
  const setTime = (v: number) => usePlayClock.setState({ time: v });
  const setDuration = (v: number) => usePlayClock.setState({ duration: v });
  const [expanded, setExpanded] = useState(false);
  const collapse = useCallback(() => setExpanded(false), []);

  // 全屏页的逐字填充要逐帧读 currentTime
  useEffect(() => {
    setAudioElement(audio.current);
    return () => setAudioElement(null);
  });

  usePlaybackReporter(audio, track?.report ?? null);

  // 没带地址的曲目 (音声系列): 轮到它时取地址, 补回队列 —— 补完 track.src 变化, 下面的 effect 接着放
  useEffect(() => {
    if (!track || track.src || !track.load) return;
    const key = track.key;
    track
      .load()
      .then((patch) => {
        if (!patch.src) throw new Error("no src");
        usePlayerStore.getState().patchTrack(key, patch);
      })
      .catch(() => {
        setPlaying(false);
        toast(t("loadFailed"));
      });
  }, [track, setPlaying, t]);

  // 换曲: 挂上音源并放 (HLS 按需经 hls.js; 有续播点就从那里开始)。
  // ⭐ 清理函数会卸掉音源 (attachStream) —— 队列被清空 (点 ✕) 时这一段的清理随之执行, 声音停下。
  useEffect(() => {
    const el = audio.current;
    if (!el || !track?.src) return;
    setTime(0);
    setDuration(track.durationSeconds ?? 0);
    const startAt = track.startAt;
    const onMeta = () => {
      if (startAt && startAt > 0 && Number.isFinite(el.duration) && startAt < el.duration - 5) el.currentTime = startAt;
    };
    el.addEventListener("loadedmetadata", onMeta, { once: true });
    const detach = attachStream(el, track.src, {
      onReady: () => {
        if (usePlayerStore.getState().playing) el.play().catch(() => setPlaying(false));
      },
      onFatal: () => {
        // ⭐ 放不了就提示并跳下一首 —— 不打断连续收听; 已是最后一首则停下
        const { index, queue } = usePlayerStore.getState();
        toast(t(index + 1 < queue.length ? "skipFailed" : "trackFailed"));
        next();
      },
    });
    return () => {
      el.removeEventListener("loadedmetadata", onMeta);
      detach();
    };
  }, [track?.key, track?.src, setPlaying]); // eslint-disable-line react-hooks/exhaustive-deps

  // 播放 / 暂停跟着 store 走
  useEffect(() => {
    const el = audio.current;
    if (!el || !track?.src) return;
    if (playing && el.paused) el.play().catch(() => setPlaying(false));
    if (!playing && !el.paused) el.pause();
  }, [playing, track, setPlaying]);

  // Media Session: 系统媒体控制
  useEffect(() => {
    if (typeof navigator === "undefined" || !("mediaSession" in navigator)) return;
    if (!track) {
      // ⭐ 队列清空 (点 ✕): 系统媒体控制里不该还挂着上一首, 媒体键也不该再指向播放条
      navigator.mediaSession.metadata = null;
      for (const action of ["play", "pause", "nexttrack", "previoustrack"] as const) {
        navigator.mediaSession.setActionHandler(action, null);
      }
      return;
    }
    // ⚠️ 音声在系统媒体控制里一律只显示「音声」(见 voiceMask.ts)
    navigator.mediaSession.metadata = new MediaMetadata(
      isVoice(track)
        ? { title: tv("label"), artist: "" }
        : { title: track.title, artist: track.artist ?? "", artwork: track.coverUrl ? [{ src: track.coverUrl, sizes: "512x512" }] : [] },
    );
    navigator.mediaSession.setActionHandler("play", () => setPlaying(true));
    navigator.mediaSession.setActionHandler("pause", () => setPlaying(false));
    navigator.mediaSession.setActionHandler("nexttrack", next);
    navigator.mediaSession.setActionHandler("previoustrack", prev);
  }, [track, next, prev, setPlaying, tv]);

  if (!track) return <audio ref={audio} hidden />;

  const open = () => setExpanded(true);
  const seek = (v: number) => {
    if (audio.current) audio.current.currentTime = v;
    setTime(v);
  };
  const pct = duration ? Math.min(100, (time / duration) * 100) : 0;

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
      {expanded && <NowPlaying onClose={collapse} />}
      <div role="region" aria-label={t("label")} className={s.dock} data-dock>
        <button type="button" className={s.left} onClick={open} aria-label={t("nowPlaying")}>
          <span className={s.thumb}>
            {track.kind === "voice" && !track.coverUrl && track.voiceId ? (
              <VoiceArt id={track.voiceId} />
            ) : (
              <DeskCover url={track.coverUrl} aspect={1} alt={masked ? "" : track.title} sizes={SIZES.thumb} />
            )}
          </span>
          <span style={{ minWidth: 0 }}>
            <span className={s.title} style={{ display: "block" }}>
              {masked ? tv("label") : track.title}
            </span>
            {!masked && track.artist && (
              <span className={s.artist} style={{ display: "block" }}>
                {track.artist}
              </span>
            )}
          </span>
        </button>
        <div className={s.ctl}>
          <button type="button" className={cn(s.btn, s.prev)} onClick={prev} aria-label={t("prev")}>
            <SkipBack fill="currentColor" />
          </button>
          <button type="button" className={cn(s.btn, s.pp)} onClick={toggle} aria-label={playing ? t("pause") : t("play")}>
            {playing ? <Pause fill="currentColor" /> : <Play fill="currentColor" style={{ marginLeft: 2 }} />}
          </button>
          <button type="button" className={s.btn} onClick={next} aria-label={t("next")}>
            <SkipForward fill="currentColor" />
          </button>
        </div>
        <div className={s.right}>
          <span className={s.time}>
            {clock(time)} / {duration ? clock(duration) : "--:--"}
          </span>
          <button type="button" className={cn(s.btn, s.lyr)} onClick={open} aria-label={t("lyrics")} aria-pressed={expanded}>
            <ListMusic />
          </button>
          <button type="button" className={s.btn} onClick={stop} aria-label={t("close")}>
            <X />
          </button>
        </div>
        <input
          type="range"
          className={s.seek}
          min={0}
          max={duration || 0}
          step={1}
          value={Math.min(time, duration || 0)}
          onChange={(e) => seek(Number(e.target.value))}
          aria-label={t("seek")}
          style={{ "--p": `${pct}%` } as CSSProperties}
        />
      </div>
    </>
  );
}
