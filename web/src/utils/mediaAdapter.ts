/**
 * ========================================
 * Media Adapter - 媒体类型转换器
 * ========================================
 *
 * 将各种媒体类型转换为统一的 MediaItemBase 格式
 * 用于 MediaDetailModal 组件统一显示
 */

import type {
  Anime,
  Av,
  UraAnime,
  Threed,
  Album,
  Drama,
  AnimeInfo,
  VideoInfo,
  UraAnimeInfo,
  ThreeDInfo,
  AlbumInfo,
} from "@/types/media";
import type { AnimeDetail } from "@/api/anime";
import type { DramaDetail } from "@/api/drama";
import type { AvDetail } from "@/api/av";
import type { UraAnimeDetail } from "@/api/ura-anime";
import type { ThreedDetail } from "@/api/threed";
import type { ClipDetail } from "@/api/clip";
import type { MovieDetail } from "@/api/movie";

/**
 * 媒体项类型
 */
export type MediaItemType = "anime" | "av" | "ura_anime" | "threed" | "clip" | "album" | "drama" | "movie";

/**
 * 集数/曲目信息
 */
export interface EpisodeInfo {
  id: number;
  num: number;
  title?: string;
  description?: string;
  duration?: number;
  thumbnail?: string;
  videoPath?: string;
  airDate?: string;
  viewCount?: number;
}

/**
 * 通用媒体项接口 - 所有媒体类型的统一抽象
 */
export interface MediaItemBase {
  id: number;
  itemType: MediaItemType;

  // 显示信息
  title: string; // 主标题 (中文优先)
  subtitle?: string; // 副标题 (日文/主演)
  description?: string; // 简介
  imageURL: string; // 封面图

  // 播放相关
  folderURL: string; // 视频/音频文件夹路径
  mediaFormat?: "hls" | "mp4" | "mkv";
  totalEpisodes: number; // 总集数/曲目数
  episodes?: EpisodeInfo[]; // 集数详情列表

  // 统计
  viewCount: number;
  favoriteCount: number;

  // 其他
  releaseDate?: string;
  category?: string; // 类型/分类
  tags?: string[]; // 标签

  // 富元数据 (目前仅电影填充; 其余资源留空 → 详情弹窗自动不渲染对应区块)。
  // 放在通用结构而非 movie 专属类型: 让 drama/anime 将来补齐元数据后能直接受益,
  // 避免维护两套详情组件导致样式漂移。
  backdropURL?: string; // 横版剧照 16:9 — 详情页顶部大图
  titleOriginal?: string; // 原名 (外语片)
  tagline?: string; // 一句话标语
  rating?: number; // 评分 0-10 (0/undefined = 无评分)
  runtime?: number; // 片长(分钟)
  director?: string; // 导演 (逗号分隔)
  country?: string; // 制片地区 (逗号分隔)

  // drama 补充 (2026-08-23 接入 TMDb)
  seasonNumber?: number; // 季号 — 同一部剧的不同季是独立条目, 标题上看不出来
  episodeRuntime?: number; // 单集时长(分钟), 与 runtime(全片时长) 语义不同, 故分开

  // av 补充 (2026-08-23 DB 扩列后; 其余资源留空即不渲染)
  code?: string; // 番号 (标题下独立一行, 对齐 iOS AvDetailView)
  titleEn?: string; // 英文标题
  actors?: string; // 出演者 (逗号分隔; 与 subtitle 分离, 避免 ja locale 把出演者当标题显示)
  label?: string; // レーベル (与 maker 是两个维度)
  series?: string; // シリーズ
  stillURLs?: string[]; // 剧照完整 URL (后端已拼接, 顺序 jp-1..N)
  /**
   * 封面形态: poster 竖版 (默认) / wide 横版 (av)。
   * wide 时详情弹窗把封面当顶部 hero 铺满, 不再渲染左侧竖框 (横图塞竖框会压成细条)。
   */
  coverLayout?: "poster" | "wide";
}

// ========================================
// 新类型转换器 (geass_v2)
// ========================================

/**
 * 将 Anime 转换为通用媒体格式
 */
export function animeToMediaItem(anime: Anime): MediaItemBase {
  return {
    id: anime.id,
    itemType: "anime",
    title: anime.titleCn,
    subtitle: anime.titleJp,
    description: anime.description,
    imageURL: anime.coverUrl,
    folderURL: anime.mediaFolder,
    mediaFormat: anime.mediaFormat,
    totalEpisodes: anime.totalEpisodes,
    episodes: anime.episodes?.map((ep) => ({
      id: ep.id,
      num: ep.episodeNum,
      title: ep.title,
      description: ep.description,
      duration: ep.duration,
      thumbnail: ep.thumbnail,
      videoPath: ep.videoPath,
      airDate: ep.airDate,
      viewCount: ep.viewCount,
    })),
    viewCount: anime.viewCount,
    favoriteCount: anime.favoriteCount,
    releaseDate: anime.releaseDate,
    category: anime.animeType,
    tags: anime.tags?.map((t) => t.nameCn),
  };
}

/**
 * 将新 BFF 的 AnimeDetail 转换为通用媒体格式 (geass-go)。
 *
 * 与旧 animeToMediaItem 的差异:
 *   - 输入是新契约的 AnimeDetail (anime + episodes[].url + tagIds), 非旧 Anime
 *   - folderURL/mediaFormat 留空: 新模型每集 URL 由服务端拼好, 播放走 playerStore
 *   - tags 由调用方传入名称 (tagIds → 名称需 tag 字典, 在页面层解析)
 *
 * @param detail   getAnimeById 返回的详情
 * @param tagNames 调用方按 tagIds 解析好的标签名 (可选)
 */
export function animeDetailToMediaItem(detail: AnimeDetail, tagNames?: string[]): MediaItemBase {
  const a = detail.anime;
  return {
    id: a.id,
    itemType: "anime",
    title: a.titleCn,
    subtitle: a.titleJp,
    description: a.description,
    imageURL: a.coverUrl,
    folderURL: "", // 新模型无 folder; 播放 URL 由 playerStore (每集完整 URL) 提供
    totalEpisodes: a.totalEpisodes ?? detail.episodes.length,
    episodes: detail.episodes.map((e) => ({
      id: e.id,
      num: e.episodeNum,
      title: e.title,
    })),
    viewCount: a.viewCount ?? 0,
    favoriteCount: a.favoriteCount ?? 0,
    releaseDate: a.releaseDate ?? undefined,
    category: a.animeType,
    tags: tagNames,
  };
}

/**
 * 将新 BFF 的 DramaDetail 转换为通用媒体格式 (geass-go)。
 * 同 animeDetailToMediaItem: folderURL 留空 (播放走 playerStore), tags 由调用方传名称。
 * drama 集 (DramaEpisode) 只有 episodeNum + url, 无独立 id/title。
 */
export function dramaDetailToMediaItem(detail: DramaDetail, tagNames?: string[]): MediaItemBase {
  const d = detail.drama;
  return {
    id: d.id,
    itemType: "drama",
    title: d.titleCn,
    subtitle: d.titleOriginal,
    description: d.description,
    imageURL: d.coverUrl,
    folderURL: "",
    totalEpisodes: d.totalEpisodes ?? detail.episodes.length,
    // title 来自 drama_episodes 子表 (2026-08-23 起有数据); 缺省时选集网格自动退化为纯编号
    episodes: detail.episodes.map((e) => ({ id: e.episodeNum, num: e.episodeNum, title: e.title })),
    viewCount: d.viewCount ?? 0,
    favoriteCount: d.favoriteCount ?? 0,
    releaseDate: d.releaseDate ?? undefined,
    category: d.country,
    tags: tagNames,
    // 富元数据 (TMDb)
    backdropURL: d.backdropUrl || undefined,
    titleOriginal: d.titleOriginal || undefined,
    rating: d.rating || undefined,
    director: d.director || undefined,
    actors: d.actors || undefined,
    country: d.country || undefined,
    seasonNumber: d.seasonNumber || undefined,
    episodeRuntime: d.episodeRuntime || undefined,
    stillURLs: detail.stillUrls?.length ? detail.stillUrls : undefined,
  };
}

/**
 * 将新 BFF 的 AvDetail 转换为通用媒体格式 (geass-go)。
 * av 单视频: totalEpisodes=1, 唯一播放 URL (detail.url) 由调用方存入 playerStore。
 */
export function avDetailToMediaItem(detail: AvDetail, tagNames?: string[]): MediaItemBase {
  const a = detail.av;
  return {
    id: a.id,
    itemType: "av",
    title: a.title || a.code,
    // subtitle 留空: 此前放 actress, 但弹窗在 ja locale 把 subtitle 当主标题显示 → 出演者变标题
    imageURL: a.coverUrl,
    folderURL: "",
    totalEpisodes: 1,
    episodes: [{ id: a.id, num: 1, title: a.title }],
    viewCount: a.viewCount ?? 0,
    favoriteCount: a.favoriteCount ?? 0,
    releaseDate: a.releaseDate ?? undefined,
    category: a.maker,
    tags: tagNames,
    // 富元数据
    code: a.code,
    titleEn: a.titleEn || undefined,
    actors: a.actress || undefined,
    label: a.label || undefined,
    series: a.series || undefined,
    director: a.director || undefined,
    runtime: a.duration || undefined,
    stillURLs: detail.stillUrls?.length ? detail.stillUrls : undefined,
    // 封面是 DMM 封套横版 (800×538): 作为顶部 hero 展示
    backdropURL: a.coverUrl,
    coverLayout: "wide",
  };
}

/**
 * 将新 BFF 的 UraAnimeDetail 转换为通用媒体格式 (geass-go)。
 * 里番单视频: totalEpisodes=1, 唯一 URL (detail.url) 由调用方存入 playerStore。
 */
export function uraAnimeDetailToMediaItem(detail: UraAnimeDetail, tagNames?: string[]): MediaItemBase {
  const u = detail.uraAnime;
  return {
    id: u.id,
    itemType: "ura_anime",
    title: u.titleJp,
    subtitle: u.series,
    description: u.description,
    imageURL: u.coverUrl,
    folderURL: "",
    totalEpisodes: 1,
    episodes: [{ id: u.id, num: 1, title: u.titleJp }],
    viewCount: u.viewCount ?? 0,
    favoriteCount: u.favoriteCount ?? 0,
    releaseDate: u.releaseDate ?? undefined,
    category: u.studio,
    tags: tagNames,
  };
}

/**
 * Threed 详情 → MediaItemBase (多集型, episodes 来自后端拼好的分集列表)。
 * URL 不在 MediaItemBase 里, 由页面 episodeUrlsRef (num→url) 暂存喂 player。
 */
export function threedDetailToMediaItem(detail: ThreedDetail, tagNames?: string[]): MediaItemBase {
  const t = detail.threed;
  const eps = detail.episodes ?? [];
  return {
    id: t.id,
    itemType: "threed",
    title: t.title,
    subtitle: t.studio,
    description: t.description,
    imageURL: t.coverUrl ?? "",
    folderURL: "",
    totalEpisodes: eps.length > 0 ? eps.length : t.totalEpisodes,
    // 无 episodes 表, 用 num 当唯一 id (同一作品内唯一, EpisodeList key 用; play 用 num)
    episodes: eps.map((e) => ({ id: e.num, num: e.num, title: String(e.num) })),
    viewCount: t.viewCount ?? 0,
    favoriteCount: t.favoriteCount ?? 0,
    releaseDate: t.releaseDate ?? undefined,
    category: t.studio,
    tags: tagNames,
  };
}

/**
 * Clip 详情 → MediaItemBase (多集型, episodes 来自后端拼好的分集列表)。
 * URL 不在 MediaItemBase 里, 由页面 episodeUrlsRef (num→url) 暂存喂 player。
 * subtitle/category 用 actors (演员是 clip 最有意义的副信息)。
 */
export function clipDetailToMediaItem(detail: ClipDetail, tagNames?: string[]): MediaItemBase {
  const c = detail.clip;
  const eps = detail.episodes ?? [];
  return {
    id: c.id,
    itemType: "clip",
    title: c.title,
    subtitle: c.actors,
    description: c.description,
    imageURL: c.coverUrl ?? "",
    folderURL: "",
    totalEpisodes: eps.length > 0 ? eps.length : c.totalEpisodes,
    // 无 episodes 表, 用 num 当唯一 id (同一作品内唯一, EpisodeList key 用; play 用 num)
    episodes: eps.map((e) => ({ id: e.num, num: e.num, title: String(e.num) })),
    viewCount: c.viewCount ?? 0,
    favoriteCount: c.favoriteCount ?? 0,
    releaseDate: c.releaseDate ?? undefined,
    category: c.maker,
    tags: tagNames,
  };
}

/**
 * 电影详情 → 通用媒体格式。
 *
 * 电影恒单集: episodes 恒 1 条 (后端拼好的扁平 URL), 与其他资源同形状,
 * 播放路径无需为电影特判。富元数据 (剧照/评分/片长/导演...) 一并带出,
 * 供详情弹窗渲染更完整的电影信息。
 */
export function movieDetailToMediaItem(detail: MovieDetail, tagNames?: string[]): MediaItemBase {
  const m = detail.movie;
  const eps = detail.episodes ?? [];
  return {
    id: m.id,
    itemType: "movie",
    title: m.titleCn,
    subtitle: m.titleOriginal || m.actors,
    description: m.description,
    imageURL: m.coverUrl ?? "",
    folderURL: "",
    totalEpisodes: 1,
    episodes: eps.map((e) => ({ id: e.num, num: e.num, title: String(e.num) })),
    viewCount: m.viewCount ?? 0,
    favoriteCount: m.favoriteCount ?? 0,
    releaseDate: m.releaseDate ?? undefined,
    tags: tagNames,
    // 富元数据
    backdropURL: m.backdropUrl || undefined,
    titleOriginal: m.titleOriginal || undefined,
    tagline: m.tagline || undefined,
    rating: m.rating || undefined,
    runtime: m.runtime || undefined,
    director: m.director || undefined,
    country: m.country || undefined,
  };
}

/**
 * 将 UraAnime 转换为通用媒体格式
 */
export function uraAnimeToMediaItem(ura: UraAnime): MediaItemBase {
  return {
    id: ura.id,
    itemType: "ura_anime",
    title: ura.titleCn || ura.titleJp,
    subtitle: ura.titleJp,
    description: ura.description,
    imageURL: ura.coverUrl,
    folderURL: ura.mediaFolder,
    mediaFormat: ura.mediaFormat,
    totalEpisodes: ura.episodes,
    viewCount: ura.viewCount,
    favoriteCount: ura.favoriteCount,
    releaseDate: ura.releaseDate,
    category: ura.genre,
    tags: ura.tags?.map((t) => t.nameCn),
  };
}

/**
 * 将 Threed 转换为通用媒体格式
 */
export function threedToMediaItem(threed: Threed): MediaItemBase {
  return {
    id: threed.id,
    itemType: "threed",
    title: threed.titleCn,
    subtitle: threed.titleJp,
    description: threed.description,
    imageURL: threed.coverUrl,
    folderURL: threed.videoUrl, // 3D 直接使用 videoUrl
    mediaFormat: threed.mediaFormat,
    totalEpisodes: 1, // 3D 默认1集
    viewCount: threed.viewCount,
    favoriteCount: threed.favoriteCount,
    releaseDate: threed.releaseDate,
    category: threed.category,
  };
}

/**
 * 将 Album 转换为通用媒体格式
 */
export function albumToMediaItem(album: Album): MediaItemBase {
  return {
    id: album.id,
    itemType: "album",
    title: album.title,
    subtitle: album.artist,
    description: album.description,
    imageURL: album.coverUrl || "",
    folderURL: album.folderPath || "",
    totalEpisodes: album.totalTracks,
    viewCount: album.playCount,
    favoriteCount: album.favoriteCount,
    releaseDate: album.releaseDate,
    category: album.category,
  };
}

/**
 * 将 Drama 转换为通用媒体格式
 */
export function dramaToMediaItem(drama: Drama): MediaItemBase {
  return {
    id: drama.id,
    itemType: "drama",
    title: drama.titleCn,
    subtitle: drama.titleOriginal || drama.actors,
    description: drama.description,
    imageURL: drama.coverUrl,
    folderURL: drama.mediaFolder,
    mediaFormat: drama.mediaFormat,
    totalEpisodes: drama.totalEpisodes,
    viewCount: drama.viewCount,
    favoriteCount: drama.favoriteCount,
    releaseDate: drama.releaseDate,
    category: drama.country,
    tags: drama.tags?.map((t) => t.nameCn),
  };
}

// ========================================
// 旧类型转换器 (兼容)
// ========================================

/**
 * 将旧 AnimeInfo 转换为通用媒体格式
 * @deprecated 使用 animeToMediaItem 替代
 */
export function animeInfoToMediaItem(anime: AnimeInfo): MediaItemBase {
  return {
    id: anime.animeID,
    itemType: "anime",
    title: anime.cnName,
    subtitle: anime.jpName,
    description: anime.description,
    imageURL: anime.imageURL,
    folderURL: anime.folderURL,
    totalEpisodes: anime.episodes,
    viewCount: anime.viewCount,
    favoriteCount: anime.favoriteCount,
    releaseDate: anime.releaseDate,
    category: anime.animeType,
  };
}

/**
 * 将旧 VideoInfo 转换为通用媒体格式
 * @deprecated 使用 avToMediaItem 替代
 */
export function videoInfoToMediaItem(video: VideoInfo): MediaItemBase {
  return {
    id: video.videoID,
    itemType: "av",
    title: video.videoName,
    subtitle: video.leadingActors,
    imageURL: video.imageURL,
    folderURL: video.folderURL,
    totalEpisodes: 1,
    viewCount: video.viewCount,
    favoriteCount: video.favoriteCount,
    category: video.videoType,
  };
}

/**
 * 将旧 UraAnimeInfo 转换为通用媒体格式
 * @deprecated 使用 uraAnimeToMediaItem 替代
 */
export function uraAnimeInfoToMediaItem(ura: UraAnimeInfo): MediaItemBase {
  return {
    id: ura.uraAnimeID,
    itemType: "ura_anime",
    title: ura.title,
    subtitle: ura.remarks,
    imageURL: ura.imageURL,
    folderURL: ura.videoURL,
    totalEpisodes: 1,
    viewCount: ura.views,
    favoriteCount: ura.favoriteCount,
    releaseDate: ura.releaseDate,
  };
}

/**
 * 将旧 ThreeDInfo 转换为通用媒体格式
 * @deprecated 使用 threedToMediaItem 替代
 */
export function threeDInfoToMediaItem(threed: ThreeDInfo): MediaItemBase {
  return {
    id: threed.threeDID,
    itemType: "threed",
    title: threed.cnTitle,
    subtitle: threed.jpTitle,
    imageURL: threed.imageURL,
    folderURL: threed.videoURL,
    totalEpisodes: 1,
    viewCount: threed.views,
    favoriteCount: threed.favoriteCount,
    releaseDate: threed.releaseDate,
  };
}

/**
 * 将旧 AlbumInfo 转换为通用媒体格式
 * @deprecated 使用 albumToMediaItem 替代
 */
export function albumInfoToMediaItem(album: AlbumInfo): MediaItemBase {
  return {
    id: album.albumId,
    itemType: "album",
    title: album.title,
    subtitle: album.artist,
    description: album.description,
    imageURL: album.coverPath,
    folderURL: album.folderPath,
    totalEpisodes: album.totalTracks,
    viewCount: album.playCount,
    favoriteCount: album.favoriteCount,
    releaseDate: album.releaseDate,
    category: album.category,
  };
}
