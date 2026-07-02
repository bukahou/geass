"use client";

import { useEffect, useState, useMemo } from "react";
import Image from "next/image";
import { X, Play, Music } from "lucide-react";
import { useTranslations } from "next-intl";
import { getAlbumById } from "@/api/album";
import { buildCoverUrl } from "@/utils/media-url";
import type { Album, Track } from "@/types/media";

// Map API response to frontend Album type
function mapApiAlbum(apiAlbum: any): Album {
  return {
    id: apiAlbum.albumId || apiAlbum.id,
    title: apiAlbum.title,
    artist: apiAlbum.artist,
    category: apiAlbum.category,
    coverUrl: apiAlbum.coverPath || apiAlbum.coverUrl,
    folderPath: apiAlbum.folderPath,
    releaseDate: apiAlbum.releaseDate,
    totalTracks: apiAlbum.totalTracks || 0,
    description: apiAlbum.description,
    playCount: apiAlbum.playCount || 0,
    favoriteCount: apiAlbum.favoriteCount || 0,
    createdAt: apiAlbum.createdAt,
    updatedAt: apiAlbum.updatedAt,
    tracks: apiAlbum.tracks?.map(mapApiTrack),
  };
}

// Map API response to frontend Track type
function mapApiTrack(apiTrack: any): Track {
  return {
    id: apiTrack.trackId || apiTrack.id,
    albumId: apiTrack.albumId,
    title: apiTrack.title,
    filePath: apiTrack.url || apiTrack.filePath, // 新 BFF Track.url 是完整音频 URL
    duration: apiTrack.durationSeconds || apiTrack.duration,
    trackNum: apiTrack.trackNumber || apiTrack.trackNum,
    lyrics: apiTrack.lyrics,
    playCount: apiTrack.playCount || 0,
    favoriteCount: apiTrack.favoriteCount || 0,
    createdAt: apiTrack.createdAt,
    album: apiTrack.album ? mapApiAlbum(apiTrack.album) : undefined,
  };
}

interface MusicAlbumDetailModalProps {
  albumId: number | null;
  isOpen: boolean;
  onClose: () => void;
  onPlayAlbum?: (tracks: Track[], startIndex: number) => void;
}

export function MusicAlbumDetailModal({
  albumId,
  isOpen,
  onClose,
  onPlayAlbum,
}: MusicAlbumDetailModalProps) {
  const t = useTranslations("music");
  const [album, setAlbum] = useState<Album | null>(null);
  const [loading, setLoading] = useState(false);

  // Fetch album detail
  useEffect(() => {
    if (!albumId || !isOpen) return;
    setLoading(true);
    getAlbumById(albumId)
      .then((detail: any) => {
        // 新 BFF 返回裸 AlbumDetail { album, tracks }
        if (detail?.album) {
          setAlbum(mapApiAlbum({ ...detail.album, tracks: detail.tracks }));
        }
      })
      .catch((err) => console.error("Failed to load album detail:", err))
      .finally(() => setLoading(false));
  }, [albumId, isOpen]);

  // Normalize tracks with album info
  const normalizedTracks: Track[] = useMemo(() => {
    if (!album?.tracks) return [];
    return album.tracks.map((t) => ({
      ...t,
      album: t.album || album,
    }));
  }, [album]);

  // ESC to close
  useEffect(() => {
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === "Escape" && isOpen) {
        onClose();
      }
    };
    window.addEventListener("keydown", handleEsc);
    return () => window.removeEventListener("keydown", handleEsc);
  }, [isOpen, onClose]);

  // Prevent background scroll
  useEffect(() => {
    if (isOpen) {
      document.body.style.overflow = "hidden";
    } else {
      document.body.style.overflow = "";
    }
    return () => {
      document.body.style.overflow = "";
    };
  }, [isOpen]);

  if (!isOpen) return null;

  const coverUrl = album?.coverUrl
    ? buildCoverUrl(album.coverUrl, "album")
    : "/images/default_album.svg";

  return (
    <>
      {/* Backdrop */}
      <div
        className="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm animate-in fade-in duration-300"
        onClick={onClose}
      />

      {/* Modal */}
      <div
        className="fixed inset-4 sm:inset-auto sm:left-1/2 sm:top-1/2 sm:-translate-x-1/2 sm:-translate-y-1/2
                   z-50 w-auto sm:w-full sm:max-w-4xl
                   max-h-[85vh] overflow-hidden
                   bg-white dark:bg-gray-800 rounded-2xl shadow-2xl
                   animate-in fade-in zoom-in-95 duration-300
                   flex flex-col sm:flex-row"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Close button */}
        <button
          onClick={onClose}
          className="absolute top-3 right-3 z-10 p-2 rounded-full
                     bg-black/20 hover:bg-black/40 dark:bg-white/20 dark:hover:bg-white/40
                     text-white dark:text-gray-200 transition-colors"
        >
          <X className="w-5 h-5" />
        </button>

        {loading ? (
          <div className="flex-1 flex items-center justify-center text-gray-400 py-20">
            {t("loading")}
          </div>
        ) : !album ? (
          <div className="flex-1 flex items-center justify-center text-gray-400 py-20">
            {t("noData")}
          </div>
        ) : (
          <>
            {/* Left: Cover + Info */}
            <div className="w-full sm:w-[38%] p-6 sm:p-8 flex flex-col items-center gap-4 sm:gap-6 overflow-y-auto border-b sm:border-b-0 sm:border-r border-gray-200 dark:border-white/10">
              <Image
                src={coverUrl}
                alt={album.title || "Album Cover"}
                width={280}
                height={280}
                className="rounded-lg shadow-lg object-cover w-48 h-48 sm:w-64 sm:h-64"
              />

              <div className="text-center space-y-2 sm:space-y-3">
                <h2 className="text-xl sm:text-2xl font-semibold text-gray-800 dark:text-gray-100">
                  {album.title}
                </h2>
                <p className="text-gray-500 dark:text-gray-400">{album.artist}</p>
                {album.description && (
                  <p className="text-sm text-gray-400 dark:text-gray-500 leading-relaxed mt-2 sm:mt-4 whitespace-pre-line line-clamp-4">
                    {album.description}
                  </p>
                )}
              </div>

              <div className="flex items-center gap-3 text-xs text-gray-400 dark:text-gray-500">
                {album.category && <span>{album.category}</span>}
                <span>{normalizedTracks.length} {t("tracks")}</span>
              </div>

              {/* Play all button */}
              {normalizedTracks.length > 0 && (
                <button
                  onClick={() => onPlayAlbum?.(normalizedTracks, 0)}
                  className="mt-2 px-4 py-2 rounded-lg bg-gradient-to-r from-violet-500 to-emerald-500 hover:from-violet-600 hover:to-emerald-600 text-white text-sm transition flex items-center gap-2"
                >
                  <Play className="w-4 h-4 fill-current" />
                  <span>{t("playAll")}</span>
                </button>
              )}
            </div>

            {/* Right: Track list */}
            <div className="flex-1 p-6 sm:p-8 overflow-y-auto">
              <h3 className="text-lg font-semibold mb-4 border-b border-gray-200 dark:border-white/10 pb-2 text-gray-800 dark:text-gray-100">
                {t("trackList")} ({normalizedTracks.length})
              </h3>

              <div className="space-y-1">
                {normalizedTracks.map((track, index) => (
                  <div
                    key={track.id}
                    className="flex items-center justify-between px-4 py-2 rounded-lg hover:bg-gray-100 dark:hover:bg-white/5 transition group cursor-pointer"
                    onClick={() => onPlayAlbum?.(normalizedTracks, index)}
                  >
                    <div className="flex items-center gap-3 truncate">
                      <span className="text-gray-400 dark:text-gray-500 w-6 text-right text-sm">
                        {index + 1}
                      </span>
                      <span className="truncate max-w-[200px] sm:max-w-[280px] text-gray-700 dark:text-gray-200">
                        {track.title}
                      </span>
                    </div>

                    <button
                      onClick={(e) => {
                        e.stopPropagation();
                        onPlayAlbum?.(normalizedTracks, index);
                      }}
                      className="p-2 rounded-full hover:bg-violet-500/20 dark:hover:bg-violet-600/20 transition opacity-0 group-hover:opacity-100"
                      title={t("playFromHere")}
                    >
                      <Play className="w-4 h-4 text-violet-600 dark:text-violet-400" />
                    </button>
                  </div>
                ))}

                {normalizedTracks.length === 0 && (
                  <div className="flex flex-col items-center justify-center py-8 text-gray-400">
                    <Music className="w-12 h-12 mb-2" />
                    <p className="text-sm">{t("noTracks")}</p>
                  </div>
                )}
              </div>
            </div>
          </>
        )}
      </div>
    </>
  );
}

export default MusicAlbumDetailModal;
