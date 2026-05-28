/**
 * ========================================
 * Media URL Builder - 媒体 URL 构建工具
 * ========================================
 *
 * 根据 folderURL 和媒体格式生成完整播放地址
 */

const MEDIA_BASE_URL = "/media";

/**
 * 媒体格式类型
 */
export type MediaFormat = "hls" | "mp4" | "mkv";

/**
 * 视频 URL 信息
 */
export interface VideoUrlInfo {
  url: string;
  episodeNum: number;
  label: string;
}

/**
 * 根据 folderURL、集数和媒体格式生成完整播放地址列表
 */
export function buildVideoUrls(
  folderURL: string,
  episodes: number,
  format?: MediaFormat
): VideoUrlInfo[] {
  if (!folderURL) return [];

  // 确保以 / 结尾
  const baseFolder = folderURL.endsWith("/") ? folderURL : `${folderURL}/`;
  const urls: VideoUrlInfo[] = [];

  for (let i = 1; i <= episodes; i++) {
    const episodeNum = String(i).padStart(2, "0"); // 01, 02, ...

    let url: string;

    // 根据路径特征判断 URL 格式
    if (format === "hls" || baseFolder.includes("_hls/")) {
      if (baseFolder.includes("/anime_hls/") || baseFolder.includes("/drama_hls/")) {
        // 动漫/电视剧 HLS: /anime_hls/xxx/01/index.m3u8, /drama_hls/xxx/season01/01/index.m3u8
        url = `${MEDIA_BASE_URL}${baseFolder}${episodeNum}/index.m3u8`;
      } else if (
        baseFolder.includes("/lifan_hls/") ||
        baseFolder.includes("/ura_hls/")
      ) {
        // 里番 HLS: /lifan_hls/xxx/index.m3u8 (单集)
        url = `${MEDIA_BASE_URL}${baseFolder}index.m3u8`;
      } else if (baseFolder.includes("/video_hls/")) {
        // 视频 HLS: /video_hls/xxx/index.m3u8
        url = `${MEDIA_BASE_URL}${baseFolder}index.m3u8`;
      } else if (baseFolder.includes("/threed_hls/")) {
        // 3D HLS: /threed_hls/xxx/index.m3u8
        url = `${MEDIA_BASE_URL}${baseFolder}index.m3u8`;
      } else {
        // 通用 HLS
        url = `${MEDIA_BASE_URL}${baseFolder}${episodeNum}/index.m3u8`;
      }
    } else if (format === "mkv") {
      // MKV 格式
      url = `${MEDIA_BASE_URL}${baseFolder}${episodeNum}.mkv`;
    } else {
      // MP4 兜底: /videos/xxx/01.mp4
      url = `${MEDIA_BASE_URL}${baseFolder}${episodeNum}.mp4`;
    }

    urls.push({
      url,
      episodeNum: i,
      label: episodeNum,
    });
  }

  return urls;
}

/**
 * 构建单个视频 URL (用于单集媒体)
 */
export function buildSingleVideoUrl(
  folderURL: string,
  format?: MediaFormat
): string {
  if (!folderURL) return "";

  // 如果已经是完整 URL
  if (folderURL.startsWith("http")) return folderURL;

  // 如果已经包含文件扩展名
  if (
    folderURL.endsWith(".m3u8") ||
    folderURL.endsWith(".mp4") ||
    folderURL.endsWith(".mkv")
  ) {
    return `${MEDIA_BASE_URL}${folderURL}`;
  }

  // 确保以 / 结尾
  const baseFolder = folderURL.endsWith("/") ? folderURL : `${folderURL}/`;

  if (format === "hls" || baseFolder.includes("_hls/")) {
    return `${MEDIA_BASE_URL}${baseFolder}index.m3u8`;
  } else if (format === "mkv") {
    return `${MEDIA_BASE_URL}${baseFolder}01.mkv`;
  } else {
    return `${MEDIA_BASE_URL}${baseFolder}01.mp4`;
  }
}

/**
 * 构建图片完整 URL
 */
export function buildImageUrl(imageURL: string): string {
  if (!imageURL) return "/placeholder.png";
  if (imageURL.startsWith("http")) return imageURL;
  if (imageURL.startsWith("/")) return `${MEDIA_BASE_URL}${imageURL}`;
  return `${MEDIA_BASE_URL}/${imageURL}`;
}

/**
 * 构建特定集数的视频 URL
 */
export function buildEpisodeUrl(
  folderURL: string,
  episodeNum: number,
  format?: MediaFormat
): string {
  if (!folderURL) return "";

  // 确保以 / 结尾
  const baseFolder = folderURL.endsWith("/") ? folderURL : `${folderURL}/`;
  const episode = String(episodeNum).padStart(2, "0");

  if (format === "hls" || baseFolder.includes("_hls/")) {
    if (baseFolder.includes("/anime_hls/") || baseFolder.includes("/drama_hls/")) {
      // 动漫/电视剧 HLS: 带集数文件夹
      return `${MEDIA_BASE_URL}${baseFolder}${episode}/index.m3u8`;
    }
    // 其他 HLS 类型通常是单集
    return `${MEDIA_BASE_URL}${baseFolder}index.m3u8`;
  } else if (format === "mkv") {
    return `${MEDIA_BASE_URL}${baseFolder}${episode}.mkv`;
  } else {
    return `${MEDIA_BASE_URL}${baseFolder}${episode}.mp4`;
  }
}

/**
 * 获取媒体类型的中文标签
 */
export function getMediaTypeLabel(type: string, locale: string = "zh"): string {
  const labels: Record<string, Record<string, string>> = {
    anime: { zh: "动漫", ja: "アニメ" },
    drama: { zh: "电视剧", ja: "ドラマ" },
    av: { zh: "视频", ja: "動画" },
    ura_anime: { zh: "里番", ja: "裏アニメ" },
    threed: { zh: "3D", ja: "3D" },
    album: { zh: "音乐", ja: "音楽" },
  };

  return labels[type]?.[locale] || type;
}

/**
 * 构建视频缩略图 URL
 * 支持直接路径或基于 folderURL 构建
 */
export function buildThumbnailUrl(thumbnailPath: string): string {
  if (!thumbnailPath) return "";
  if (thumbnailPath.startsWith("http")) return thumbnailPath;
  if (thumbnailPath.startsWith("/")) return `${MEDIA_BASE_URL}${thumbnailPath}`;
  return `${MEDIA_BASE_URL}/${thumbnailPath}`;
}
