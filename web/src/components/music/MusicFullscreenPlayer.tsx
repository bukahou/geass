"use client";

/**
 * 全屏音乐播放器。
 * - lg+: 左封面/信息/控制 (30%) + 右歌词面板 (60%) 双栏 (桌面客户端式)
 * - <lg: 两态切换 (≈ iOS NowPlayingView): 唱盘态 (大封面 + 紧凑歌词窗, 点歌词展开)
 *   ⇄ 歌词态 (48px 小头部 + 全屏歌词, 点头部收起); 进度/控制条两态共用固定底部
 * 背景 = 封面主色调渐变 (useDominantColor)。
 */
import Image from "next/image";
import { X, Play, Pause, SkipBack, SkipForward, Repeat, Repeat1, Shuffle, ArrowRight, ChevronDown } from "lucide-react";
import { useState } from "react";
import { useMusicPlayerContext } from "@/context/MusicPlayerContext";
import { buildCoverUrl } from "@/utils/media-url";
import type { PlayMode } from "@/hooks/useMusicPlayer";
import { LyricsPanel } from "./LyricsPanel";
import { useDominantColor } from "./useDominantColor";

interface MusicFullscreenPlayerProps {
  isOpen: boolean;
  onClose: () => void;
}

function PlayModeIcon({ mode }: { mode: PlayMode }) {
  switch (mode) {
    case "repeat-all":
      return <Repeat className="w-5 h-5" />;
    case "repeat-one":
      return <Repeat1 className="w-5 h-5" />;
    case "shuffle":
      return <Shuffle className="w-5 h-5" />;
    default:
      return <ArrowRight className="w-5 h-5" />;
  }
}

function playModeLabel(mode: PlayMode): string {
  switch (mode) {
    case "repeat-all": return "列表循环";
    case "repeat-one": return "单曲循环";
    case "shuffle": return "随机播放";
    default: return "顺序播放";
  }
}

function formatTime(sec: number): string {
  if (!sec || isNaN(sec)) return "0:00";
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return `${m}:${s.toString().padStart(2, "0")}`;
}

export function MusicFullscreenPlayer({ isOpen, onClose }: MusicFullscreenPlayerProps) {
  const player = useMusicPlayerContext();
  const track = player.currentTrack;
  // <lg 两态: false = 唱盘态 / true = 歌词态
  const [lyricsExpanded, setLyricsExpanded] = useState(false);

  const coverUrl = track?.album?.coverUrl
    ? buildCoverUrl(track.album.coverUrl, "album")
    : "/placeholder.svg";
  const colors = useDominantColor(coverUrl);

  if (!isOpen) return null;

  // 进度条 + 控制按钮 (桌面左栏 / 移动底部共用)
  const progressAndControls = (
    <>
      <div className="w-full max-w-sm space-y-2">
        <input
          type="range"
          min={0}
          max={player.duration || 0}
          step="0.1"
          value={player.currentTime}
          onChange={(e) => player.seek(parseFloat(e.target.value))}
          className="w-full h-2 accent-violet-500 cursor-pointer rounded-full bg-white/20"
        />
        <div className="flex justify-between text-sm text-white/60">
          <span>{formatTime(player.currentTime)}</span>
          <span>{formatTime(player.duration)}</span>
        </div>
      </div>

      <div className="flex items-center gap-6">
        <button
          onClick={player.togglePlayMode}
          className={`p-3 rounded-full transition-colors ${
            player.playMode !== "sequential"
              ? "text-violet-400 bg-white/10"
              : "text-white/60 hover:text-white hover:bg-white/10"
          }`}
          title={playModeLabel(player.playMode)}
        >
          <PlayModeIcon mode={player.playMode} />
        </button>
        <button onClick={player.prevTrack} className="p-3 rounded-full text-white hover:bg-white/10 transition-colors">
          <SkipBack className="w-7 h-7" />
        </button>
        <button
          onClick={player.togglePlay}
          className="p-5 rounded-full bg-violet-500 hover:bg-violet-400 text-white transition-colors shadow-lg"
        >
          {player.isPlaying ? <Pause className="w-8 h-8" /> : <Play className="w-8 h-8 ml-1" />}
        </button>
        <button onClick={player.nextTrack} className="p-3 rounded-full text-white hover:bg-white/10 transition-colors">
          <SkipForward className="w-7 h-7" />
        </button>
        {/* 对称占位 (与播放模式钮等宽) */}
        <div className="w-11 h-11" />
      </div>
    </>
  );

  const songInfo = (
    <div className="text-center space-y-1.5 max-w-sm px-4">
      <h2 className="text-xl sm:text-2xl lg:text-3xl font-bold text-white truncate">
        {track?.title || "未在播放"}
      </h2>
      <p className="text-base lg:text-lg text-white/70 truncate">{track?.album?.artist || "未知歌手"}</p>
      <p className="text-sm text-white/50 truncate">{track?.album?.title || ""}</p>
    </div>
  );

  return (
    <div
      className="fixed inset-0 z-[100] flex flex-col animate-in fade-in duration-300"
      style={{
        background: `linear-gradient(135deg, ${colors.primary} 0%, ${colors.mid} 50%, ${colors.dark} 100%)`,
      }}
    >
      <button
        onClick={onClose}
        className="absolute top-[calc(1rem+env(safe-area-inset-top))] right-4 lg:top-6 lg:right-6 z-10 p-3 rounded-full bg-white/10 hover:bg-white/20 text-white transition-colors"
        aria-label="close"
      >
        <X className="w-6 h-6" />
      </button>

      {/* ===== <lg: 两态 (唱盘 ⇄ 歌词) ===== */}
      <div className="lg:hidden relative flex-1 flex flex-col min-h-0 px-6 pt-[calc(3.5rem+env(safe-area-inset-top))] pb-[calc(1.25rem+env(safe-area-inset-bottom))]">
        {lyricsExpanded ? (
          <>
            {/* 歌词态: 小头部 (点击收起) + 全屏歌词 */}
            <button
              onClick={() => setLyricsExpanded(false)}
              className="shrink-0 flex items-center gap-3 mb-3 text-left w-full"
            >
              <div className="relative w-12 h-12 rounded-lg overflow-hidden shrink-0">
                <Image src={coverUrl} alt="" fill sizes="48px" className="object-cover" />
              </div>
              <div className="flex-1 min-w-0">
                <p className="text-white font-semibold text-sm truncate">{track?.title || "未在播放"}</p>
                <p className="text-white/55 text-xs truncate">{track?.album?.artist || ""}</p>
              </div>
              <ChevronDown className="w-5 h-5 text-white/50 shrink-0" />
            </button>
            <div className="flex-1 min-h-0">
              <LyricsPanel lyrics={track?.lyrics} currentTime={player.currentTime} onSeek={player.seek} />
            </div>
          </>
        ) : (
          <div className="flex-1 min-h-0 flex flex-col items-center justify-center gap-5">
            {/* 唱盘态: 大封面 + 信息 + 紧凑歌词窗 (点击展开) */}
            <div className="relative w-52 h-52 sm:w-64 sm:h-64 rounded-2xl overflow-hidden shadow-2xl shrink-0">
              <Image
                src={coverUrl}
                alt={track?.title || "Album cover"}
                fill
                sizes="256px"
                className={`object-cover ${player.isPlaying ? "animate-pulse-slow" : ""}`}
              />
            </div>
            {songInfo}
            <div
              className="w-full h-32 min-h-0 cursor-pointer"
              onClick={() => setLyricsExpanded(true)}
            >
              <LyricsPanel lyrics={track?.lyrics} currentTime={player.currentTime} />
            </div>
          </div>
        )}

        {/* 两态共用: 进度 + 控制 (固定底部) */}
        <div className="shrink-0 flex flex-col items-center gap-3 pt-3">
          {progressAndControls}
        </div>
      </div>

      {/* ===== lg+: 双栏 (桌面客户端式) ===== */}
      <div className="hidden lg:flex relative flex-1 flex-row items-stretch gap-8 px-12 py-12 overflow-auto">
        <div className="flex flex-col items-center justify-center gap-6 w-[30%] min-w-[320px] shrink-0">
          <div className="relative w-96 h-96 rounded-2xl overflow-hidden shadow-2xl">
            <Image
              src={coverUrl}
              alt={track?.title || "Album cover"}
              fill
              sizes="400px"
              className={`object-cover ${player.isPlaying ? "animate-pulse-slow" : ""}`}
            />
          </div>
          {songInfo}
          {progressAndControls}
        </div>

        <div className="w-[60%] flex flex-col mr-8 xl:mr-16">
          <h3 className="text-lg font-semibold text-white/80 mb-4 text-left">歌词</h3>
          <div className="flex-1 rounded-xl bg-white/5 backdrop-blur-md p-8 overflow-hidden border border-white/10">
            <LyricsPanel lyrics={track?.lyrics} currentTime={player.currentTime} onSeek={player.seek} />
          </div>
        </div>
      </div>
    </div>
  );
}

export default MusicFullscreenPlayer;
