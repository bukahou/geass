/**
 * ========================================
 * Album API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/album), 底层调 orval 生成函数 (src/api/generated/album)。
 *
 * 双实体: 专辑 /api/albums/* + 音轨 /api/tracks/*。
 *   listAlbums({order|category}) / searchAlbums({by:title|artist}) / randomAlbums({limit}) / getAlbumById(id)
 *   searchTracks({keyword}) / randomTracks({limit}) / getTrackById(id)
 * 音频播放: Track.url 是服务端拼好的完整音频 URL (替代旧 buildAudioUrl(filePath))。
 */
export {
  listAlbums,
  searchAlbums,
  randomAlbums,
  getAlbumById,
  searchTracks,
  randomTracks,
  getTrackById,
} from "@/api/generated/album/album";

export type {
  Album,
  Track,
  AlbumDetail,
  TrackDetail,
  AlbumPage,
  TrackPage,
} from "@/api/generated/model";
