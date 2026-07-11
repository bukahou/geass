"use client";

import Image from "next/image";
import { Play, Pause, SkipForward, X } from "lucide-react";
import { useState, useRef, useCallback, useEffect } from "react";
import { useMusicPlayerContext } from "@/context/MusicPlayerContext";
import { buildCoverUrl } from "@/utils/media-url";
import { MusicFullscreenPlayer } from "./MusicFullscreenPlayer";

/**
 * Floating mini music controller for non-/music pages.
 * Only visible when a track is loaded and has been played.
 * Supports drag to reposition.
 */
export function MusicFloatingPlayer() {
  const player = useMusicPlayerContext();
  const [fullscreenOpen, setFullscreenOpen] = useState(false);
  const [dismissed, setDismissed] = useState(false);

  // Drag state
  const [position, setPosition] = useState({ x: -1, y: -1 });
  const [isDragging, setIsDragging] = useState(false);
  const dragOffset = useRef({ x: 0, y: 0 });
  const containerRef = useRef<HTMLDivElement>(null);
  const hasDragged = useRef(false);

  // Initialize default position (bottom-right; <lg 抬高让出底部 tab 栏, 窄屏收紧右缘)
  useEffect(() => {
    if (position.x === -1 && position.y === -1) {
      const isMobile = window.innerWidth < 1024;
      setPosition({
        x: Math.max(8, window.innerWidth - 320),
        y: window.innerHeight - (isMobile ? 160 : 100),
      });
    }
  }, [position.x, position.y]);

  // Reset dismissed state when track changes
  useEffect(() => {
    setDismissed(false);
  }, [player.currentTrack?.id]);

  // Drag handlers
  const handlePointerDown = useCallback(
    (e: React.PointerEvent) => {
      // Don't start drag on buttons
      if ((e.target as HTMLElement).closest("button")) return;

      const el = containerRef.current;
      if (!el) return;

      hasDragged.current = false;
      setIsDragging(true);
      dragOffset.current = {
        x: e.clientX - position.x,
        y: e.clientY - position.y,
      };
      el.setPointerCapture(e.pointerId);
    },
    [position]
  );

  const handlePointerMove = useCallback(
    (e: React.PointerEvent) => {
      if (!isDragging) return;
      hasDragged.current = true;

      const newX = Math.max(
        0,
        Math.min(e.clientX - dragOffset.current.x, window.innerWidth - 300)
      );
      const newY = Math.max(
        0,
        Math.min(e.clientY - dragOffset.current.y, window.innerHeight - 72)
      );
      setPosition({ x: newX, y: newY });
    },
    [isDragging]
  );

  const handlePointerUp = useCallback(
    (e: React.PointerEvent) => {
      if (!isDragging) return;
      setIsDragging(false);
      const el = containerRef.current;
      if (el) el.releasePointerCapture(e.pointerId);
    },
    [isDragging]
  );

  // Click cover to open fullscreen (only if not dragged)
  const handleCoverClick = useCallback(() => {
    if (!hasDragged.current) {
      setFullscreenOpen(true);
    }
  }, []);

  // Close: stop playback and dismiss
  const handleClose = useCallback(() => {
    player.clearPlaylist();
    setDismissed(true);
  }, [player]);

  const track = player.currentTrack;

  // Only show when there's a track and it has been interacted with
  const shouldShow =
    track && (player.isPlaying || player.currentTime > 0) && !dismissed;

  if (!shouldShow) return null;

  const coverUrl = track?.album?.coverUrl
    ? buildCoverUrl(track.album.coverUrl, "album")
    : "/placeholder.svg";

  return (
    <>
      <div
        ref={containerRef}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
        className={`fixed z-50 flex items-center gap-3 px-3 py-2
                   bg-white/95 dark:bg-gray-800/95 backdrop-blur-md
                   rounded-2xl shadow-lg border border-gray-200 dark:border-white/10
                   select-none touch-none
                   ${isDragging ? "cursor-grabbing scale-105" : "cursor-grab"}
                   transition-shadow duration-200 hover:shadow-xl`}
        style={{
          left: position.x,
          top: position.y,
          width: 300,
        }}
      >
        {/* Cover thumbnail */}
        <div
          onClick={handleCoverClick}
          className="relative w-11 h-11 rounded-lg overflow-hidden flex-shrink-0 cursor-pointer hover:scale-105 transition-transform"
        >
          <Image
            src={coverUrl}
            alt={track?.title || ""}
            fill
            sizes="44px"
            className="object-cover"
            draggable={false}
          />
        </div>

        {/* Track info */}
        <div className="flex flex-col min-w-0 flex-1">
          <span className="text-sm font-medium truncate text-gray-800 dark:text-gray-100">
            {track?.title || ""}
          </span>
          <span className="text-xs text-gray-500 dark:text-gray-400 truncate">
            {track?.album?.artist || ""}
          </span>
        </div>

        {/* Controls */}
        <div className="flex items-center gap-1 flex-shrink-0">
          {/* Play/Pause */}
          <button
            onClick={player.togglePlay}
            className="p-1.5 rounded-full hover:bg-gray-200 dark:hover:bg-white/10 transition"
          >
            {player.isPlaying ? (
              <Pause className="w-5 h-5 text-gray-700 dark:text-gray-200" />
            ) : (
              <Play className="w-5 h-5 text-gray-700 dark:text-gray-200" />
            )}
          </button>

          {/* Next */}
          <button
            onClick={player.nextTrack}
            className="p-1.5 rounded-full hover:bg-gray-200 dark:hover:bg-white/10 transition"
          >
            <SkipForward className="w-4 h-4 text-gray-600 dark:text-gray-300" />
          </button>

          {/* Close */}
          <button
            onClick={handleClose}
            className="p-1.5 rounded-full hover:bg-red-100 dark:hover:bg-red-900/30 transition"
          >
            <X className="w-4 h-4 text-gray-400 hover:text-red-500 dark:hover:text-red-400" />
          </button>
        </div>
      </div>

      {/* Fullscreen Player */}
      <MusicFullscreenPlayer
        isOpen={fullscreenOpen}
        onClose={() => setFullscreenOpen(false)}
      />
    </>
  );
}

export default MusicFloatingPlayer;
