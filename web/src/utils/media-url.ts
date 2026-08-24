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


// ========================================
// BaseMediaInfo Converters (for MediaCard compatibility)
// ========================================


