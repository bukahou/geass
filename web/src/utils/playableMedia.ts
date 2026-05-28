/**
 * ========================================
 * Playable Media Loader
 * ========================================
 * 收藏/历史列表只存轻量 mediaInfo (id/title/coverUrl), 不足以播放。
 * 点击时按 mediaType 取对应资源的完整详情 (含 episodes + 完整播放 URL),
 * 构建可播放的 MediaItemBase + 每集 URL 表 (供 playerStore 切集用)。
 *
 * 复用各资源已有的 getXxxById + detail→MediaItemBase 适配器。
 */
import { getAnimeById } from "@/api/anime";
import { getDramaById } from "@/api/drama";
import { getAvById } from "@/api/av";
import { getUraAnimeById } from "@/api/ura-anime";
import {
  animeDetailToMediaItem,
  dramaDetailToMediaItem,
  avDetailToMediaItem,
  uraAnimeDetailToMediaItem,
  type MediaItemBase,
} from "@/utils/mediaAdapter";

export interface PlayableMedia {
  item: MediaItemBase;
  episodeUrls: Map<number, string>; // 集号 → 完整 URL
}

/**
 * 按 mediaType + mediaId 取可播放详情。
 * 支持 anime / drama / av / ura_anime (收藏/历史的可播放类型)。其余返回 null。
 */
export async function loadPlayableMedia(
  mediaType: string,
  mediaId: number
): Promise<PlayableMedia | null> {
  switch (mediaType) {
    case "anime": {
      const d = await getAnimeById(mediaId);
      return {
        item: animeDetailToMediaItem(d),
        episodeUrls: new Map(d.episodes.map((e) => [e.episodeNum, e.url])),
      };
    }
    case "drama": {
      const d = await getDramaById(mediaId);
      return {
        item: dramaDetailToMediaItem(d),
        episodeUrls: new Map(d.episodes.map((e) => [e.episodeNum, e.url])),
      };
    }
    case "av": {
      const d = await getAvById(mediaId);
      return {
        item: avDetailToMediaItem(d),
        episodeUrls: new Map([[1, d.url]]), // 单视频
      };
    }
    case "ura_anime": {
      const d = await getUraAnimeById(mediaId);
      return {
        item: uraAnimeDetailToMediaItem(d),
        episodeUrls: new Map([[1, d.url]]), // 单视频
      };
    }
    default:
      return null;
  }
}
