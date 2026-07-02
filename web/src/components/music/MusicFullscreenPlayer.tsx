"use client";

import Image from "next/image";
import { X, Play, Pause, SkipBack, SkipForward, Repeat, Repeat1, Shuffle, ArrowRight } from "lucide-react";
import { useState, useEffect, useRef } from "react";
import { useMusicPlayerContext } from "@/context/MusicPlayerContext";
import { buildCoverUrl } from "@/utils/media-url";
import type { PlayMode } from "@/hooks/useMusicPlayer";

interface MusicFullscreenPlayerProps {
  isOpen: boolean;
  onClose: () => void;
}

// Extract dominant color from image using canvas
function useDominantColor(imageUrl: string): { primary: string; mid: string; dark: string } {
  const [colors, setColors] = useState({
    primary: "rgb(60, 60, 80)",
    mid: "rgb(40, 40, 55)",
    dark: "rgb(15, 15, 20)"
  });

  useEffect(() => {
    if (!imageUrl || imageUrl === "/placeholder.svg") {
      setColors({
        primary: "rgb(60, 60, 80)",
        mid: "rgb(40, 40, 55)",
        dark: "rgb(15, 15, 20)"
      });
      return;
    }

    const img = document.createElement("img");
    img.crossOrigin = "anonymous";
    img.src = imageUrl;

    img.onload = () => {
      try {
        const canvas = document.createElement("canvas");
        const ctx = canvas.getContext("2d");
        if (!ctx) return;

        // Sample a small area for performance
        canvas.width = 50;
        canvas.height = 50;
        ctx.drawImage(img, 0, 0, 50, 50);

        const imageData = ctx.getImageData(0, 0, 50, 50).data;
        let r = 0, g = 0, b = 0, count = 0;

        // Sample every 4th pixel for speed
        for (let i = 0; i < imageData.length; i += 16) {
          r += imageData[i];
          g += imageData[i + 1];
          b += imageData[i + 2];
          count++;
        }

        if (count > 0) {
          r = Math.floor(r / count);
          g = Math.floor(g / count);
          b = Math.floor(b / count);

          // Create color variants - all opaque
          const primary = `rgb(${r}, ${g}, ${b})`;
          const mid = `rgb(${Math.floor(r * 0.5)}, ${Math.floor(g * 0.5)}, ${Math.floor(b * 0.5)})`;
          const dark = `rgb(${Math.floor(r * 0.15)}, ${Math.floor(g * 0.15)}, ${Math.floor(b * 0.15)})`;

          setColors({ primary, mid, dark });
        }
      } catch (e) {
        // CORS or other error, use default
        setColors({
          primary: "rgb(60, 60, 80)",
          mid: "rgb(40, 40, 55)",
          dark: "rgb(15, 15, 20)"
        });
      }
    };

    img.onerror = () => {
      setColors({
        primary: "rgb(60, 60, 80)",
        mid: "rgb(40, 40, 55)",
        dark: "rgb(15, 15, 20)"
      });
    };
  }, [imageUrl]);

  return colors;
}

function PlayModeIcon({ mode }: { mode: PlayMode }) {
  switch (mode) {
    case "repeat-all":
      return <Repeat className="w-5 h-5" />;
    case "repeat-one":
      return <Repeat1 className="w-5 h-5" />;
    case "shuffle":
      return <Shuffle className="w-5 h-5" />;
    case "sequential":
    default:
      return <ArrowRight className="w-5 h-5" />;
  }
}

function getPlayModeLabel(mode: PlayMode): string {
  switch (mode) {
    case "repeat-all": return "列表循环";
    case "repeat-one": return "单曲循环";
    case "shuffle": return "随机播放";
    case "sequential": return "顺序播放";
    default: return "顺序播放";
  }
}

export function MusicFullscreenPlayer({ isOpen, onClose }: MusicFullscreenPlayerProps) {
  const player = useMusicPlayerContext();
  const track = player.currentTrack;

  const formatTime = (sec: number) => {
    if (!sec || isNaN(sec)) return "0:00";
    const m = Math.floor(sec / 60);
    const s = Math.floor(sec % 60);
    return `${m}:${s.toString().padStart(2, "0")}`;
  };

  const coverUrl = track?.album?.coverUrl
    ? buildCoverUrl(track.album.coverUrl, "album")
    : "/placeholder.svg";

  // Extract dominant color from cover
  const colors = useDominantColor(coverUrl);

  if (!isOpen) return null;

  return (
    <div
      className="fixed inset-0 z-[100] flex flex-col animate-in fade-in duration-300"
      style={{
        background: `linear-gradient(135deg, ${colors.primary} 0%, ${colors.mid} 50%, ${colors.dark} 100%)`
      }}
    >

      {/* Close button */}
      <button
        onClick={onClose}
        className="absolute top-6 right-6 z-10 p-3 rounded-full bg-white/10 hover:bg-white/20 text-white transition-colors"
      >
        <X className="w-6 h-6" />
      </button>

      {/* Main content */}
      <div className="relative flex-1 flex flex-col lg:flex-row items-center lg:items-stretch gap-8 px-6 lg:px-12 py-12 overflow-auto">
        {/* Left: Cover + Info + Controls - 30% */}
        <div className="flex flex-col items-center justify-center gap-6 w-full lg:w-[30%] lg:min-w-[320px] shrink-0">
          {/* Album cover */}
          <div className="relative w-64 h-64 sm:w-80 sm:h-80 lg:w-96 lg:h-96 rounded-2xl overflow-hidden shadow-2xl">
            <Image
              src={coverUrl}
              alt={track?.title || "Album cover"}
              fill
              sizes="400px"
              className={`object-cover ${player.isPlaying ? "animate-pulse-slow" : ""}`}
            />
          </div>

          {/* Song info */}
          <div className="text-center space-y-2 max-w-sm">
            <h2 className="text-2xl sm:text-3xl font-bold text-white truncate">
              {track?.title || "未在播放"}
            </h2>
            <p className="text-lg text-white/70 truncate">
              {track?.album?.artist || "未知歌手"}
            </p>
            <p className="text-sm text-white/50">
              {track?.album?.title || ""}
            </p>
          </div>

          {/* Progress bar */}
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

          {/* Controls */}
          <div className="flex items-center gap-6">
            {/* Play mode */}
            <button
              onClick={player.togglePlayMode}
              className={`p-3 rounded-full transition-colors ${
                player.playMode !== "sequential"
                  ? "text-violet-400 bg-white/10"
                  : "text-white/60 hover:text-white hover:bg-white/10"
              }`}
              title={getPlayModeLabel(player.playMode)}
            >
              <PlayModeIcon mode={player.playMode} />
            </button>

            {/* Previous */}
            <button
              onClick={player.prevTrack}
              className="p-3 rounded-full text-white hover:bg-white/10 transition-colors"
            >
              <SkipBack className="w-7 h-7" />
            </button>

            {/* Play/Pause */}
            <button
              onClick={player.togglePlay}
              className="p-5 rounded-full bg-violet-500 hover:bg-violet-400 text-white transition-colors shadow-lg"
            >
              {player.isPlaying ? (
                <Pause className="w-8 h-8" />
              ) : (
                <Play className="w-8 h-8 ml-1" />
              )}
            </button>

            {/* Next */}
            <button
              onClick={player.nextTrack}
              className="p-3 rounded-full text-white hover:bg-white/10 transition-colors"
            >
              <SkipForward className="w-7 h-7" />
            </button>

            {/* Placeholder for symmetry */}
            <div className="w-11 h-11" />
          </div>
        </div>

        {/* Right: Lyrics - 60% with right margin */}
        <div className="w-full lg:w-[60%] h-64 lg:h-auto flex flex-col lg:mr-8 xl:mr-16">
          <h3 className="text-lg font-semibold text-white/80 mb-4 text-center lg:text-left">
            歌词
          </h3>
          <div className="flex-1 rounded-xl bg-white/5 backdrop-blur-md p-6 lg:p-8 overflow-y-auto border border-white/10">
            {track?.lyrics ? (
              <div className="text-white/80 whitespace-pre-line leading-relaxed text-center lg:text-left text-lg">
                {track.lyrics}
              </div>
            ) : (
              <div className="flex items-center justify-center h-full text-white/40 text-xl">
                未收录
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

export default MusicFullscreenPlayer;
