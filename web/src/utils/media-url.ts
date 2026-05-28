/**
 * ========================================
 * Media URL Utilities (geass_v2)
 * ========================================
 * Handles URL building for media assets (covers, videos, audio)
 */

import type { MediaType, Anime, Av, UraAnime, Threed, Album, Drama, BaseMediaInfo } from "@/types/media";

/**
 * Media server base URLs
 * CF Pages 静态部署直接走绝对域名，由 NEXT_PUBLIC_MEDIA_URL build-time 注入
 */
const MEDIA_SERVER_URL = process.env.NEXT_PUBLIC_MEDIA_URL || "https://s3-static.bukahou.com";
const COVER_BASE_PATH = "/covers";
const VIDEO_BASE_PATH = "/videos";

/**
 * Build cover image URL
 * @param coverUrl - Relative path from database (e.g., "anime/attack-on-titan/cover.jpg")
 * @param mediaType - Optional media type for path prefix
 */
export function buildCoverUrl(coverUrl: string | undefined | null, mediaType?: MediaType): string {
  if (!coverUrl) {
    return "/placeholder.svg";
  }

  // If already absolute URL, return as-is
  if (coverUrl.startsWith("http://") || coverUrl.startsWith("https://")) {
    return coverUrl;
  }

  // Strip /media or media/ prefix to avoid double /media
  let cleanPath = coverUrl;
  if (cleanPath.startsWith("/media/")) {
    cleanPath = cleanPath.slice("/media".length);
  } else if (cleanPath.startsWith("media/")) {
    cleanPath = cleanPath.slice("media".length);
  }

  // If starts with /, treat as relative to media server
  if (cleanPath.startsWith("/")) {
    return `${MEDIA_SERVER_URL}${cleanPath}`;
  }

  // Build full URL
  return `${MEDIA_SERVER_URL}${COVER_BASE_PATH}/${cleanPath}`;
}

/**
 * Build video URL from media folder and format
 * @param mediaFolder - Relative folder path (e.g., "anime/attack-on-titan")
 * @param mediaFormat - Video format (hls, mp4, mkv)
 * @param episodeNum - Optional episode number for anime
 */
export function buildVideoUrl(
  mediaFolder: string | undefined | null,
  mediaFormat: "hls" | "mp4" | "mkv" = "hls",
  episodeNum?: number
): string {
  if (!mediaFolder) {
    return "";
  }

  // Clean the path
  let folder = mediaFolder;
  if (folder.startsWith("./")) {
    folder = folder.slice(2);
  }
  if (folder.startsWith("/")) {
    folder = folder.slice(1);
  }

  // Build URL based on format
  if (mediaFormat === "hls") {
    const filename = episodeNum ? `ep${episodeNum.toString().padStart(2, "0")}.m3u8` : "master.m3u8";
    return `${MEDIA_SERVER_URL}${VIDEO_BASE_PATH}/${folder}/${filename}`;
  }

  const extension = mediaFormat;
  const filename = episodeNum ? `ep${episodeNum.toString().padStart(2, "0")}.${extension}` : `video.${extension}`;
  return `${MEDIA_SERVER_URL}${VIDEO_BASE_PATH}/${folder}/${filename}`;
}

/**
 * Build audio track URL
 * @param filePath - Relative file path from database
 */
export function buildAudioUrl(filePath: string | undefined | null): string {
  if (!filePath) {
    return "";
  }

  if (filePath.startsWith("http://") || filePath.startsWith("https://")) {
    return filePath;
  }

  let path = filePath;
  if (path.startsWith("./")) {
    path = path.slice(2);
  }
  if (path.startsWith("/")) {
    path = path.slice(1);
  }
  // Strip media/ prefix to avoid double /media
  if (path.startsWith("media/")) {
    path = path.slice("media/".length);
  }

  return `${MEDIA_SERVER_URL}/${path}`;
}

/**
 * Unified interface for card display
 * Normalizes different media types into a common format
 */
export interface CardDisplayData {
  id: number;
  title: string;
  subtitle?: string;
  coverUrl: string;
  viewCount: number;
  favoriteCount: number;
  mediaType: MediaType;
  extra?: {
    episodes?: number;
    duration?: number;
    code?: string;
    actress?: string;
  };
}

/**
 * Convert Anime to card display data
 */
export function animeToCard(anime: Anime, locale: "zh" | "ja" = "zh"): CardDisplayData {
  return {
    id: anime.id,
    title: locale === "zh" ? anime.titleCn : (anime.titleJp || anime.titleCn),
    subtitle: locale === "zh" ? anime.titleJp : anime.titleCn,
    coverUrl: buildCoverUrl(anime.coverUrl, "anime"),
    viewCount: anime.viewCount,
    favoriteCount: anime.favoriteCount,
    mediaType: "anime",
    extra: {
      episodes: anime.totalEpisodes,
    },
  };
}

/**
 * Convert AV to card display data
 */
export function avToCard(av: Av, locale: "zh" | "ja" = "zh"): CardDisplayData {
  return {
    id: av.id,
    title: av.code,
    subtitle: av.actress,
    coverUrl: buildCoverUrl(av.coverUrl, "av"),
    viewCount: av.viewCount,
    favoriteCount: av.favoriteCount,
    mediaType: "av",
    extra: {
      code: av.code,
      actress: av.actress,
      duration: av.duration,
    },
  };
}

/**
 * Convert UraAnime to card display data
 */
export function uraAnimeToCard(uraAnime: UraAnime, locale: "zh" | "ja" = "zh"): CardDisplayData {
  return {
    id: uraAnime.id,
    title: locale === "zh" ? (uraAnime.titleCn || uraAnime.titleJp) : uraAnime.titleJp,
    subtitle: locale === "zh" ? uraAnime.titleJp : uraAnime.titleCn,
    coverUrl: buildCoverUrl(uraAnime.coverUrl, "ura_anime"),
    viewCount: uraAnime.viewCount,
    favoriteCount: uraAnime.favoriteCount,
    mediaType: "ura_anime",
    extra: {
      episodes: uraAnime.episodes,
    },
  };
}

/**
 * Convert Threed to card display data
 */
export function threedToCard(threed: Threed, locale: "zh" | "ja" = "zh"): CardDisplayData {
  return {
    id: threed.id,
    title: locale === "zh" ? threed.titleCn : (threed.titleJp || threed.titleCn),
    subtitle: locale === "zh" ? threed.titleJp : threed.titleCn,
    coverUrl: buildCoverUrl(threed.coverUrl, "threed"),
    viewCount: threed.viewCount,
    favoriteCount: threed.favoriteCount,
    mediaType: "threed",
    extra: {
      duration: threed.duration,
    },
  };
}

/**
 * Convert Album to card display data
 */
export function albumToCard(album: Album, locale: "zh" | "ja" = "zh"): CardDisplayData {
  return {
    id: album.id,
    title: album.title,
    subtitle: album.artist,
    coverUrl: buildCoverUrl(album.coverUrl, "album"),
    viewCount: album.playCount,
    favoriteCount: album.favoriteCount,
    mediaType: "album",
    extra: {
      episodes: album.totalTracks,
    },
  };
}

/**
 * Convert Drama to card display data
 */
export function dramaToCard(drama: Drama, locale: "zh" | "ja" = "zh"): CardDisplayData {
  return {
    id: drama.id,
    title: drama.titleCn,
    subtitle: drama.titleOriginal || drama.actors,
    coverUrl: buildCoverUrl(drama.coverUrl, "drama"),
    viewCount: drama.viewCount,
    favoriteCount: drama.favoriteCount,
    mediaType: "drama",
    extra: {
      episodes: drama.totalEpisodes,
    },
  };
}

// ========================================
// BaseMediaInfo Converters (for MediaCard compatibility)
// ========================================

/**
 * Convert Anime to BaseMediaInfo for MediaCard component
 */
export function animeToBaseMedia(anime: Anime): BaseMediaInfo {
  return {
    id: anime.id,
    cnName: anime.titleCn,
    jpName: anime.titleJp || anime.titleCn,
    imageURL: buildCoverUrl(anime.coverUrl, "anime"),
    viewCount: anime.viewCount,
    favoriteCount: anime.favoriteCount,
  };
}

/**
 * Convert AV to BaseMediaInfo for MediaCard component
 */
export function avToBaseMedia(av: Av): BaseMediaInfo {
  return {
    id: av.id,
    cnName: av.code,
    jpName: av.actress,
    imageURL: buildCoverUrl(av.coverUrl, "av"),
    viewCount: av.viewCount,
    favoriteCount: av.favoriteCount,
  };
}

/**
 * Convert UraAnime to BaseMediaInfo for MediaCard component
 */
export function uraAnimeToBaseMedia(uraAnime: UraAnime): BaseMediaInfo {
  return {
    id: uraAnime.id,
    cnName: uraAnime.titleCn || uraAnime.titleJp,
    jpName: uraAnime.titleJp,
    imageURL: buildCoverUrl(uraAnime.coverUrl, "ura_anime"),
    viewCount: uraAnime.viewCount,
    favoriteCount: uraAnime.favoriteCount,
  };
}

/**
 * Convert Threed to BaseMediaInfo for MediaCard component
 */
export function threedToBaseMedia(threed: Threed): BaseMediaInfo {
  return {
    id: threed.id,
    cnName: threed.titleCn,
    jpName: threed.titleJp || threed.titleCn,
    imageURL: buildCoverUrl(threed.coverUrl, "threed"),
    viewCount: threed.viewCount,
    favoriteCount: threed.favoriteCount,
  };
}

/**
 * Convert Album to BaseMediaInfo for MediaCard component
 */
export function albumToBaseMedia(album: Album): BaseMediaInfo {
  return {
    id: album.id,
    cnName: album.title,
    jpName: album.artist,
    imageURL: buildCoverUrl(album.coverUrl, "album"),
    viewCount: album.playCount,
    favoriteCount: album.favoriteCount,
  };
}

/**
 * Convert Drama to BaseMediaInfo for MediaCard component
 */
export function dramaToBaseMedia(drama: Drama): BaseMediaInfo {
  return {
    id: drama.id,
    cnName: drama.titleCn,
    jpName: drama.titleOriginal || drama.titleCn,
    imageURL: buildCoverUrl(drama.coverUrl, "drama"),
    viewCount: drama.viewCount,
    favoriteCount: drama.favoriteCount,
  };
}
