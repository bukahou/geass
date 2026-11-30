/**
 * 专辑详情 → 播放队列。⭐ 专辑页的「播放」与今日一专的「听这张」共用这一份 (曲目地址、歌词都在详情里)。
 */
import type { MediaDetail } from "@/api/v2/generated/model";
import type { Track } from "@/store/playerStore";

export function albumTracks(detail: MediaDetail): Track[] {
  const { card, episodes } = detail;
  return episodes.map((ep) => ({
    key: `${card.mediaId}-${ep.num}`,
    title: ep.title || card.title,
    artist: card.artist,
    coverUrl: card.coverUrl,
    src: ep.url,
    durationSeconds: ep.durationSeconds,
    lyrics: ep.lyrics,
    albumId: card.mediaId,
    albumTitle: card.title,
  }));
}
