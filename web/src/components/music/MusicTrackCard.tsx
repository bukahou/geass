"use client";

import Image from "next/image";
import { Play, Pause, Heart } from "lucide-react";
import type { Track } from "@/types/media";
import { buildCoverUrl } from "@/utils/media-url";

interface MusicTrackCardProps {
  track: Track;
  isPlaying?: boolean;
  onPlay?: (track: Track) => void;
  onLike?: (track: Track) => void;
}

export function MusicTrackCard({
  track,
  isPlaying,
  onPlay,
  onLike,
}: MusicTrackCardProps) {
  const coverUrl = track.album?.coverUrl
    ? buildCoverUrl(track.album.coverUrl, "album")
    : "/images/default_album.svg";

  return (
    <div className="flex items-center justify-between bg-gray-100 dark:bg-gray-800/80 rounded-xl p-3 hover:bg-gray-200 dark:hover:bg-gray-700/80 transition-all duration-300">
      {/* Left: Cover + Info */}
      <div className="flex items-center gap-3 min-w-0 flex-1">
        <div className="relative w-12 h-12 rounded-md overflow-hidden flex-shrink-0">
          <Image
            src={coverUrl}
            alt={track.title}
            fill
            sizes="48px"
            className="object-cover"
          />
        </div>
        <div className="flex flex-col min-w-0">
          <span className="text-sm font-semibold text-gray-800 dark:text-gray-100 truncate">
            {track.title}
          </span>
          <span className="text-xs text-gray-500 dark:text-gray-400 truncate">
            {track.album?.artist ?? "Unknown Artist"}
          </span>
        </div>
      </div>

      {/* Right: Actions */}
      <div className="flex items-center gap-2 flex-shrink-0">
        <button
          onClick={() => onLike?.(track)}
          className="p-2 rounded-full hover:bg-gray-300 dark:hover:bg-white/10 transition"
        >
          <Heart className="w-4 h-4 text-gray-500 dark:text-gray-300 hover:text-pink-500 dark:hover:text-pink-400" />
        </button>
        <button
          onClick={() => onPlay?.(track)}
          className="p-2 rounded-full bg-violet-500/10 hover:bg-violet-500 dark:bg-white/10 dark:hover:bg-violet-600 transition"
        >
          {isPlaying ? (
            <Pause className="w-4 h-4 text-violet-600 dark:text-white" />
          ) : (
            <Play className="w-4 h-4 text-violet-600 dark:text-white" />
          )}
        </button>
      </div>
    </div>
  );
}

export default MusicTrackCard;
