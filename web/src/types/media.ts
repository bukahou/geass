/**
 * ========================================
 * Media Types (geass_v2)
 * ========================================
 */
import type { PageResponse, ListRequest, SearchRequest, IdRequest } from "./common";

// ========================================
// BaseMediaInfo 通用媒体接口 (用于 MediaCard 组件)
// ========================================

/**
 * Base interface for media card display
 * Compatible with both old (AnimeInfo, VideoInfo) and new (Anime, Av) types
 */
export interface BaseMediaInfo {
  id: number;
  cnName: string;
  jpName: string;
  imageURL: string;
  viewCount: number;
  favoriteCount: number;
  /** 评分 0-10 (仅 anime / movie 有此数据; 其余资源不传 → 卡片不渲染角标) */
  rating?: number;
  /**
   * 封面右下角胶囊角标 (对齐 iOS MediaDisplayable.displayEpisodeText)。
   *
   * 同一个槽位按资源特性装不同内容: 有集数概念的填集数 ("全12话" / "40集"),
   * 单体作品填片长 ("137分钟")。不传即不渲染 —— 数据缺失时静默省略,
   * 不占位也不显示 "0话"。构造见 utils/mediaBadge.ts。
   */
  badge?: string;
}

/**
 * 集数URL信息 (后端构建)
 */
export interface EpisodeUrl {
  episodeNum: number;
  url: string;
  label: string;
}

// ========================================
// Tag 标签
// ========================================

export interface Tag {
  id: number;
  nameCn: string;
  nameJp?: string;
  nameEn?: string;
  tagType: string;
  color?: string;
}

// ========================================
// Anime 动漫
// ========================================

export interface Anime {
  id: number;
  titleCn: string;
  titleJp?: string;
  titleEn?: string;
  description?: string;
  coverUrl: string;
  mediaFolder: string;
  mediaFormat: "hls" | "mp4" | "mkv";
  animeType: "TV" | "Movie" | "OVA" | "ONA" | "Special";
  totalEpisodes: number;
  isCompleted: boolean;
  studio?: string;
  director?: string;
  releaseDate?: string;
  endDate?: string;
  season?: string;
  viewCount: number;
  favoriteCount: number;
  rating?: number;
  createdAt?: string;
  updatedAt?: string;
  // 关联数据
  episodes?: AnimeEpisode[];
  tags?: Tag[];
}

export interface AnimeEpisode {
  id: number;
  animeId: number;
  episodeNum: number;
  title?: string;
  description?: string;
  duration?: number;
  thumbnail?: string;
  videoPath?: string;
  airDate?: string;
  viewCount: number;
  createdAt?: string;
}

// ========================================
// AV (原 Video)
// ========================================

export interface Av {
  id: number;
  code: string;
  title?: string;
  actress: string;
  director?: string;
  maker?: string;
  label?: string;
  series?: string;
  releaseDate?: string;
  duration?: number;
  coverUrl: string;
  mediaFolder: string;
  mediaFormat: "hls" | "mp4" | "mkv";
  viewCount: number;
  favoriteCount: number;
  createdAt?: string;
  updatedAt?: string;
  // 关联数据
  tags?: Tag[];
}

// ========================================
// UraAnime 里番
// ========================================

export interface UraAnime {
  id: number;
  titleJp: string;
  titleCn?: string;
  titleEn?: string;
  description?: string;
  coverUrl: string;
  mediaFolder: string;
  mediaFormat: "hls" | "mp4" | "mkv";
  genre?: string;
  series?: string;
  studio?: string;
  releaseDate?: string;
  releaseYear?: number;
  episodes: number;
  duration?: number;
  viewCount: number;
  favoriteCount: number;
  rating?: number;
  remarks?: string;
  createdAt?: string;
  updatedAt?: string;
  // 关联数据
  tags?: Tag[];
  // 播放URL (后端构建)
  playUrl?: string;
}

// ========================================
// ThreeD 3D内容
// ========================================

export interface Threed {
  id: number;
  titleCn: string;
  titleJp?: string;
  titleEn?: string;
  description?: string;
  coverUrl: string;
  videoUrl: string;
  mediaFormat: "hls" | "mp4" | "mkv";
  category?: string;
  genre?: string;
  creator?: string;
  releaseDate?: string;
  duration?: number;
  viewCount: number;
  favoriteCount: number;
  rating?: number;
  remarks?: string;
  createdAt?: string;
  updatedAt?: string;
}

// ========================================
// Album 专辑
// ========================================

export interface Album {
  id: number;
  title: string;
  artist: string;
  category?: string;
  coverUrl?: string;
  folderPath?: string;
  releaseDate?: string;
  totalTracks: number;
  description?: string;
  playCount: number;
  favoriteCount: number;
  createdAt?: string;
  updatedAt?: string;
  // 关联数据
  tracks?: Track[];
}

export interface Track {
  id: number;
  albumId: number;
  title: string;
  filePath: string;
  duration?: number;
  trackNum?: number;
  lyrics?: string;
  playCount: number;
  favoriteCount: number;
  createdAt?: string;
  // 关联数据
  album?: Album;
}

// ========================================
// Drama 电视剧
// ========================================

export interface Drama {
  id: number;
  titleCn: string;
  titleOriginal?: string;
  titleEn?: string;
  description?: string;
  coverUrl: string;
  mediaFolder: string;
  mediaFormat: "hls" | "mp4" | "mkv";
  dramaType?: string;
  country: string;
  genre?: string;
  totalEpisodes: number;
  isCompleted: boolean;
  director?: string;
  actors?: string;
  studio?: string;
  releaseDate?: string;
  endDate?: string;
  year?: number;
  viewCount: number;
  favoriteCount: number;
  rating?: number;
  createdAt?: string;
  updatedAt?: string;
  // 关联数据
  tags?: Tag[];
  // 播放URL列表 (后端构建)
  episodeUrls?: EpisodeUrl[];
}

// ========================================
// 媒体类型枚举
// ========================================

export type MediaType = "anime" | "av" | "ura_anime" | "threed" | "clip" | "album" | "drama" | "movie";

export interface MediaTypeInfo {
  type: MediaType;
  id: number;
}

// ========================================
// 请求类型
// ========================================

export type AnimeListRequest = ListRequest;
export type AnimeSearchRequest = SearchRequest;
export type AnimeIdRequest = IdRequest;

export interface AnimeByTypeRequest extends ListRequest {
  animeType: string;
}

export interface AnimeByTagRequest extends ListRequest {
  query: {
    tagId?: number;
    tagIds?: number[];
  };
}

export interface AnimeBySeasonRequest extends ListRequest {
  query: {
    season: string;
  };
}

export type AvListRequest = ListRequest;
export type AvSearchRequest = SearchRequest;
export type AvIdRequest = IdRequest;

export interface AvByActressRequest extends ListRequest {
  actress: string;
}

export interface AvByMakerRequest extends ListRequest {
  maker: string;
}

export interface AvByTagRequest extends ListRequest {
  tagId: number;
}

export interface AvByCodeRequest {
  code: string;
}

export type UraAnimeListRequest = ListRequest;
export type UraAnimeSearchRequest = SearchRequest;
export type UraAnimeIdRequest = IdRequest;

export interface UraAnimeByTagRequest extends ListRequest {
  query: {
    tagId: number;
  };
}

export interface UraAnimeBySeriesRequest extends ListRequest {
  series: string;
}

export interface UraAnimeByYearRequest extends ListRequest {
  query: {
    year: string;
  };
}

export type ThreedListRequest = ListRequest;
export type ThreedSearchRequest = SearchRequest;
export type ThreedIdRequest = IdRequest;

// Drama Request Types
export type DramaListRequest = ListRequest;
export type DramaSearchRequest = SearchRequest;
export type DramaIdRequest = IdRequest;

export interface DramaByCountryRequest extends ListRequest {
  country: string;
}

export interface DramaByYearRequest extends ListRequest {
  year: number;
}

export interface DramaByTagRequest extends ListRequest {
  tagId: number;
}

// Album Request Types
export type AlbumListRequest = ListRequest;
export type AlbumSearchRequest = SearchRequest;
export type AlbumIdRequest = IdRequest;

export interface AlbumByArtistRequest extends ListRequest {
  artist: string;
}

export interface AlbumByCategoryRequest extends ListRequest {
  category: string;
}

export interface TrackIdRequest {
  id: number;
}

// ========================================
// 响应类型
// ========================================

export type AnimeListResponse = PageResponse<Anime>;
export type AnimeDetailResponse = Anime;

export type AvListResponse = PageResponse<Av>;
export type AvDetailResponse = Av;

export type UraAnimeListResponse = PageResponse<UraAnime>;
export type UraAnimeDetailResponse = UraAnime;

export type ThreedListResponse = PageResponse<Threed>;
export type ThreedDetailResponse = Threed;

export type DramaListResponse = PageResponse<Drama>;
export type DramaDetailResponse = Drama;

export type AlbumListResponse = PageResponse<Album>;
export type AlbumDetailResponse = Album;
export type TrackListResponse = PageResponse<Track>;
export type TrackDetailResponse = Track;

export type TagListResponse = Tag[];

// ========================================
// 旧类型兼容 (deprecated)
// ========================================

/** @deprecated 使用 Anime 替代 */
export interface AnimeInfo {
  id: number;
  animeID: number;
  animeType: string;
  cnName: string;
  jpName: string;
  description: string;
  folderURL: string;
  imageURL: string;
  episodes: number;
  favoriteCount: number;
  viewCount: number;
  releaseDate: string;
  // 播放URL列表 (后端构建)
  episodeUrls?: EpisodeUrl[];
}

/** @deprecated 使用 Av 替代 */
export interface VideoInfo {
  videoID: number;
  videoType: string;
  leadingActors: string;
  videoName: string;
  folderURL: string;
  imageURL: string;
  viewCount: number;
  favoriteCount: number;
  // 播放URL (后端构建)
  playUrl?: string;
}

/** @deprecated 使用 UraAnime 替代 */
export interface UraAnimeInfo {
  uraAnimeID: number;
  videoURL: string;
  imageURL: string;
  releaseDate: string;
  title: string;
  views: number;
  favoriteCount: number;
  remarks: string;
  // 播放URL (后端构建)
  playUrl?: string;
}

/** @deprecated 使用 Threed 替代 */
export interface ThreeDInfo {
  threeDID: number;
  videoURL: string;
  imageURL: string;
  releaseDate: string;
  cnTitle: string;
  jpTitle: string;
  views: number;
  favoriteCount: number;
  remarks: string;
}

/** @deprecated 使用 Album 替代 */
export interface AlbumInfo {
  albumId: number;
  title: string;
  artist: string;
  category: string;
  releaseDate: string;
  totalTracks: number;
  coverPath: string;
  folderPath: string;
  description: string;
  playCount: number;
  favoriteCount: number;
}

/** @deprecated 使用 Track 替代 */
export interface TrackInfo {
  trackId: number;
  albumId: number;
  title: string;
  filePath: string;
  durationSeconds: number;
  trackNumber: number;
  lyrics: string;
  playCount: number;
  favoriteCount: number;
}

// ========================================
// 旧请求/响应类型 (deprecated)
// ========================================

/** @deprecated */
export type VideoListRequest = ListRequest;
/** @deprecated */
export interface VideoTypeRequest extends ListRequest {
  videoType: string;
}
/** @deprecated */
export type VideoSearchRequest = SearchRequest;
/** @deprecated */
export type VideoIdRequest = IdRequest;
/** @deprecated */
export type VideoListResponse = PageResponse<VideoInfo>;

/** @deprecated */
export interface AnimeTypeRequest extends ListRequest {
  animeType: string;
}
