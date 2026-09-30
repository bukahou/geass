/**
 * 歌曲卡片 → 播放队列里的一首。
 *
 * ⭐ 歌曲卡片自带 streamUrl (后端拼好的完整地址), 一次请求即可组成队列, ⛔ 不必逐首再打详情。
 * ⚠️ 一首歌可能收在多张专辑里 (albums 可能多个): 播放条上点封面回到【第一张】—— 契约: "客户端显示第一个即可"。
 * ⚠️ 歌曲卡片不带歌词 (歌词在专辑详情的曲目里), 所以从这里进队列的歌没有歌词按钮 —— 如实缺省, ⛔ 不补请求去拉。
 */
import type { MediaCard } from "@/api/v2/generated/model";
import type { Track } from "@/store/playerStore";

export function songToTrack(card: MediaCard): Track | null {
  if (!card.streamUrl) return null; // 没有播放地址的歌放不了, 不进队列
  return {
    key: `song-${card.mediaId}`,
    title: card.title,
    artist: card.artist,
    coverUrl: card.coverUrl,
    src: card.streamUrl,
    durationSeconds: card.durationSeconds,
    albumId: card.albums?.[0]?.mediaId,
  };
}

export function songsToTracks(cards: MediaCard[]): Track[] {
  return cards.flatMap((c) => {
    const t = songToTrack(c);
    return t ? [t] : [];
  });
}
