"use client";

import Image from "next/image";
import { Play } from "lucide-react";
import type { Album } from "@/types/media";
import { buildCoverUrl } from "@/utils/media-url";

interface MusicAlbumCardProps {
  album: Album;
  onClick?: (album: Album) => void;
}

export function MusicAlbumCard({ album, onClick }: MusicAlbumCardProps) {
  const coverUrl = buildCoverUrl(album.coverUrl, "album");

  return (
    <div
      className="group relative flex flex-col items-center justify-start cursor-pointer overflow-hidden
                 rounded-xl bg-gray-100 dark:bg-gray-800/80
                 shadow-md hover:shadow-xl hover:bg-gray-200 dark:hover:bg-gray-700/80
                 transition-all duration-300 h-[200px] w-full max-w-[160px]"
      onClick={() => onClick?.(album)}
    >
      {/* Cover */}
      <div className="relative w-[85%] aspect-square mt-2 overflow-hidden rounded-lg shadow-lg">
        <Image
          src={coverUrl}
          alt={album.title}
          fill
          sizes="200px"
          className="object-cover group-hover:scale-105 transition-transform duration-300"
        />
        {/* Play overlay */}
        <div className="absolute inset-0 flex items-center justify-center bg-black/30 opacity-0 group-hover:opacity-100 transition-opacity">
          <Play className="w-6 h-6 text-white drop-shadow-lg fill-current" />
        </div>
      </div>

      {/* Info */}
      <div className="flex-1 flex flex-col justify-start items-center text-center px-2 mt-1.5 w-full">
        <h3 className="text-xs font-semibold truncate text-gray-800 dark:text-gray-100 w-full">
          {album.title}
        </h3>
        <p className="text-[11px] text-gray-500 dark:text-gray-400 truncate w-full">
          {album.artist || "Unknown Artist"}
        </p>
      </div>

      {/* Category tag */}
      {album.category && (
        <span className="absolute top-2 left-2 bg-violet-600/80 text-white text-[11px] font-semibold px-2 py-[2px] rounded">
          {album.category}
        </span>
      )}
    </div>
  );
}

export default MusicAlbumCard;
