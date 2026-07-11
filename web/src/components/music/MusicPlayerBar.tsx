"use client";

import Image from "next/image";
import { Play, Pause, SkipBack, SkipForward, ListMusic, X, Repeat, Repeat1, Shuffle, ArrowRight } from "lucide-react";
import { useState } from "react";
import { useMusicPlayerContext } from "@/context/MusicPlayerContext";
import { buildCoverUrl } from "@/utils/media-url";
import { MusicFullscreenPlayer } from "./MusicFullscreenPlayer";
import type { Track } from "@/types/media";
import type { PlayMode } from "@/hooks/useMusicPlayer";

// Play mode icon component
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

// Play mode label
function getPlayModeLabel(mode: PlayMode): string {
  switch (mode) {
    case "repeat-all": return "Repeat All";
    case "repeat-one": return "Repeat One";
    case "shuffle": return "Shuffle";
    case "sequential": return "Sequential";
    default: return "Sequential";
  }
}

export function MusicPlayerBar() {
  const player = useMusicPlayerContext();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [fullscreenOpen, setFullscreenOpen] = useState(false);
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

  return (
    <>
      {/* Bottom Player Bar */}
      <div
        className="fixed bottom-[calc(3.5rem+env(safe-area-inset-bottom))] lg:bottom-0 left-1/2 -translate-x-1/2 z-40
                   w-[min(95%,1280px)] h-[80px]
                   flex items-center justify-between gap-4 sm:gap-6 px-4 sm:px-8 py-3
                   rounded-t-xl sm:rounded-xl
                   bg-white/95 dark:bg-gray-800/95
                   backdrop-blur-md border border-gray-200 dark:border-white/10
                   shadow-[0_-2px_20px_rgba(0,0,0,0.1)] dark:shadow-[0_-2px_20px_rgba(0,0,0,0.6)]
                   transition-all duration-300"
      >
        {/* Left: Cover + Info */}
        <div className="flex items-center gap-3 sm:gap-4 min-w-0 w-[30%] sm:w-[180px]">
          <div
            onClick={() => setFullscreenOpen(true)}
            className="relative w-10 h-10 sm:w-12 sm:h-12 rounded-lg overflow-hidden shadow-lg flex-shrink-0 cursor-pointer hover:scale-105 transition-transform"
          >
            <Image
              src={coverUrl}
              alt={track?.title || "Not playing"}
              fill
              sizes="48px"
              className="object-cover"
            />
          </div>
          <div className="flex flex-col min-w-0 hidden sm:flex">
            <span className="text-sm font-semibold truncate max-w-[140px] text-gray-800 dark:text-gray-100">
              {track?.title ?? "Not playing"}
            </span>
            <span className="text-xs text-gray-500 dark:text-gray-400 truncate max-w-[140px]">
              {track?.album?.artist ?? ""}
            </span>
          </div>
        </div>

        {/* Center: Controls */}
        <div className="flex-1 flex items-center justify-center gap-4 sm:gap-8 px-2 sm:px-6">
          <div className="flex items-center gap-4 sm:gap-6">
            {/* Play mode button */}
            <button
              onClick={player.togglePlayMode}
              className={`text-gray-600 dark:text-gray-300 hover:text-violet-600 dark:hover:text-violet-400 transition ${
                player.playMode !== "sequential" ? "text-violet-600 dark:text-violet-400" : ""
              }`}
              title={getPlayModeLabel(player.playMode)}
            >
              <PlayModeIcon mode={player.playMode} />
            </button>

            <button
              onClick={player.prevTrack}
              className="text-gray-600 dark:text-gray-300 hover:text-violet-600 dark:hover:text-violet-400 transition"
            >
              <SkipBack className="w-5 h-5" />
            </button>

            <button
              onClick={player.togglePlay}
              className="bg-gradient-to-r from-violet-500 to-emerald-500 p-2 sm:p-3 rounded-full hover:from-violet-600 hover:to-emerald-600 transition transform hover:scale-105 shadow-lg"
            >
              {player.isPlaying ? (
                <Pause className="w-5 h-5 sm:w-6 sm:h-6 text-white" />
              ) : (
                <Play className="w-5 h-5 sm:w-6 sm:h-6 text-white" />
              )}
            </button>

            <button
              onClick={player.nextTrack}
              className="text-gray-600 dark:text-gray-300 hover:text-violet-600 dark:hover:text-violet-400 transition"
            >
              <SkipForward className="w-5 h-5" />
            </button>
          </div>

          {/* Progress bar - hidden on mobile */}
          <div className="hidden sm:flex items-center gap-3 w-[40%] text-xs text-gray-500 dark:text-gray-400">
            <span className="w-10 text-right">
              {formatTime(player.currentTime)}
            </span>
            <input
              type="range"
              min={0}
              max={player.duration || 0}
              step="0.1"
              value={player.currentTime}
              onChange={(e) => player.seek(parseFloat(e.target.value))}
              className="flex-1 h-1.5 accent-violet-500 cursor-pointer rounded-full bg-gray-200 dark:bg-gray-700"
            />
            <span className="w-10 text-left">
              {formatTime(player.duration)}
            </span>
          </div>
        </div>

        {/* Right: Playlist button */}
        <div className="flex items-center gap-2 sm:gap-4">
          <button
            onClick={() => setDrawerOpen(true)}
            className="p-2 rounded-full hover:bg-gray-200 dark:hover:bg-white/10 transition"
          >
            <ListMusic className="w-5 h-5 sm:w-6 sm:h-6 text-gray-600 dark:text-gray-300" />
          </button>
        </div>
      </div>

      {/* Playlist Drawer */}
      {drawerOpen && (
        <>
          <div
            className="fixed inset-0 z-50 bg-black/40"
            onClick={() => setDrawerOpen(false)}
          />
          <div className="fixed right-0 top-0 bottom-0 z-50 w-[85vw] max-w-80 bg-white dark:bg-gray-800 shadow-2xl flex flex-col animate-in slide-in-from-right duration-300 pb-[env(safe-area-inset-bottom)]">
            <div className="flex items-center justify-between p-4 border-b border-gray-200 dark:border-gray-700">
              <h3 className="font-semibold text-gray-800 dark:text-gray-100">
                Playlist ({player.playlist.length})
              </h3>
              <div className="flex items-center gap-2">
                {/* Play mode indicator in drawer */}
                <button
                  onClick={player.togglePlayMode}
                  className={`p-1.5 rounded hover:bg-gray-200 dark:hover:bg-gray-700 transition ${
                    player.playMode !== "sequential" ? "text-violet-600 dark:text-violet-400" : "text-gray-600 dark:text-gray-400"
                  }`}
                  title={getPlayModeLabel(player.playMode)}
                >
                  <PlayModeIcon mode={player.playMode} />
                </button>
                <button
                  onClick={() => setDrawerOpen(false)}
                  className="p-1 rounded hover:bg-gray-200 dark:hover:bg-gray-700 transition"
                >
                  <X className="w-5 h-5 text-gray-600 dark:text-gray-400" />
                </button>
              </div>
            </div>

            {/* Play mode label */}
            <div className="px-4 py-2 text-xs text-gray-500 dark:text-gray-400 border-b border-gray-100 dark:border-gray-700">
              Mode: {getPlayModeLabel(player.playMode)}
            </div>

            <div className="flex-1 overflow-y-auto p-2">
              {player.playlist.length === 0 ? (
                <p className="text-center text-gray-400 py-8">Empty playlist</p>
              ) : (
                player.playlist.map((t, index) => (
                  <div
                    key={t.id}
                    onClick={() => player.setTrack(t)}
                    className={`flex items-center gap-3 p-3 rounded-lg cursor-pointer transition
                               ${
                                 player.currentIndex === index
                                   ? "bg-green-100 dark:bg-green-900/30"
                                   : "hover:bg-gray-100 dark:hover:bg-gray-700"
                               }`}
                  >
                    <div className="relative w-10 h-10 rounded overflow-hidden flex-shrink-0">
                      <Image
                        src={
                          t.album?.coverUrl
                            ? buildCoverUrl(t.album.coverUrl, "album")
                            : "/images/default_album.svg"
                        }
                        alt={t.title}
                        fill
                        sizes="40px"
                        className="object-cover"
                      />
                    </div>
                    <div className="flex flex-col min-w-0 flex-1">
                      <span
                        className={`text-sm font-medium truncate ${
                          player.currentIndex === index
                            ? "text-violet-600 dark:text-violet-400"
                            : "text-gray-800 dark:text-gray-200"
                        }`}
                      >
                        {t.title}
                      </span>
                      <span className="text-xs text-gray-500 dark:text-gray-400 truncate">
                        {t.album?.artist || ""}
                      </span>
                    </div>
                    {player.currentIndex === index && player.isPlaying && (
                      <div className="w-2 h-2 rounded-full bg-violet-500 animate-pulse" />
                    )}
                  </div>
                ))
              )}
            </div>
            {player.playlist.length > 0 && (
              <div className="p-4 border-t border-gray-200 dark:border-gray-700">
                <button
                  onClick={player.clearPlaylist}
                  className="w-full py-2 text-sm text-red-500 hover:bg-red-50 dark:hover:bg-red-900/20 rounded-lg transition"
                >
                  Clear playlist
                </button>
              </div>
            )}
          </div>
        </>
      )}

      {/* Fullscreen Player */}
      <MusicFullscreenPlayer
        isOpen={fullscreenOpen}
        onClose={() => setFullscreenOpen(false)}
      />
    </>
  );
}

export default MusicPlayerBar;
