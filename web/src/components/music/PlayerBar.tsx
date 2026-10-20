"use client";

/**
 * 全局播放条 —— 挂在外壳上, 切换页面不中断。
 *
 *   [封面] 曲名 / 歌手     ⏮ ▶ ⏭     0:42 ━━━━━━○──── 4:15     [词] [✕]
 *
 * ⭐ 点封面 / 曲名 / [词] 展开全屏「正在播放」(歌词 + 播放列表, 见 NowPlaying)。
 *   专辑链接挪到了全屏页里 —— 播放条上点封面是"看正在放什么", 不是"离开当前页"。
 * ⭐ 接入 Media Session: 系统的媒体键、锁屏、通知栏都能显示曲名并控制播放 ——
 *   这是网页相对 App 的现成优势, 几行就有。
 * ⭐ 当前播放的状态用琥珀 (进度条): "正在进行"的事, iOS 同款纪律。
 * ⚠️ 布局: 手机上叠在底栏之上 (bottom-14), 宽屏贴底。
 *
 * # 音声 (B6) 也走这里 —— 全站只有一个音频播放器
 * - 音声是 HLS (.m3u8): Safari 原生能放, 其余浏览器经 hls.js (按需加载, 只放音乐的人不下载它)
 * - 队列里的音声可能没带地址 (系列卡片不带): 轮到它时才调 track.load() 取, 补回队列
 * - 带 report 的曲目上报播放记录 (音声进「继续看」/ 历史), 音乐不报
 * - 带 startAt 的从该秒开始 (续播); 离结尾不到 5 秒视为已听完, 从头放
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronUp, Pause, Play, SkipBack, SkipForward, X, ListMusic } from "lucide-react";
import { useTranslations } from "next-intl";
import { currentTrack, setAudioElement, usePlayClock, usePlayerStore } from "@/store/playerStore";
import { DeskCover } from "@/components/desk";
import { VoiceArt } from "@/components/voice/VoiceArt";
import { usePlaybackReporter } from "@/components/work/usePlaybackReporter";
import { toast } from "@/store/toastStore";
import { attachStream } from "@/components/work/attachStream";
import { cn } from "@/components/desk/cn";
import { NowPlaying } from "./NowPlaying";
import { isVoice, useVoiceMasked } from "./voiceMask";
import { clock } from "./clock";

export function PlayerBar() {
  const t = useTranslations("music.player");
  const track = usePlayerStore(currentTrack);
  const tv = useTranslations("voice");
  // 私密区之外不露音声的标题 / 作者 (voiceMask.ts)
  const voiceMasked = useVoiceMasked();
  const masked = voiceMasked && isVoice(track);
  const playing = usePlayerStore((s) => s.playing);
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
  //   2026-10-20 之前清理只销毁 hls.js, mp3 的音源一直挂着: 点 ✕ 后播放条消失而声音继续。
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
      // ⭐ 放不了就提示并跳下一首 (用户 2026-10-20 裁定) —— 不打断连续收听; 已是最后一首则停下
      onFatal: () => {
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
          <button type="button" onClick={open} aria-label={t("nowPlaying")} className="group flex min-w-0 flex-1 items-center gap-3 text-left min-[900px]:max-w-72">
            <div className="relative w-11 shrink-0">
              {track.kind === "voice" && !track.coverUrl && track.voiceId ? (
                <VoiceArt id={track.voiceId} className="rounded-cover" />
              ) : (
                <DeskCover url={track.coverUrl} aspect={1} alt="" />
              )}
              <span className="absolute inset-0 flex items-center justify-center rounded-[inherit] bg-black/45 text-white opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100">
                <ChevronUp className="size-5" />
              </span>
            </div>
            <div className="flex min-w-0 flex-col">
              <span className="truncate text-row-title font-semibold text-ink">{masked ? tv("label") : track.title}</span>
              {!masked && track.artist && <span className="truncate text-card-sub text-faint">{track.artist}</span>}
            </div>
          </button>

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
            <IconButton label={t("lyrics")} onClick={open} active={expanded}>
              <ListMusic className="size-4" />
            </IconButton>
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
