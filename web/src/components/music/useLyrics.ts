"use client";

/**
 * 当前曲目的歌词: 曲目自带 (专辑详情里的曲目) 就用; 没带就按 songId 取 GET /browse/song/{id}/lyrics。
 * ⭐ 取过的记住 (同一首歌切回来不重取); 取不到 / 没有歌词返回空串。
 */
import { useEffect, useState } from "react";
import { getSongLyrics } from "@/api/v2/generated/browse/browse";
import type { Track } from "@/store/playerStore";

const cache = new Map<number, Promise<string>>();

export function useLyrics(track: Track | undefined): { lyrics: string; loading: boolean } {
  const [state, setState] = useState<{ key?: string; lyrics: string; loading: boolean }>({ lyrics: "", loading: false });
  useEffect(() => {
    if (!track) return;
    if (track.lyrics || !track.songId) {
      setState({ key: track.key, lyrics: track.lyrics ?? "", loading: false });
      return;
    }
    let alive = true;
    setState({ key: track.key, lyrics: "", loading: true });
    const songId = track.songId;
    let p = cache.get(songId);
    if (!p) {
      p = getSongLyrics(songId)
        .then((r) => r?.lyrics ?? "")
        .catch(() => {
          // 取失败不缓存: 否则一次网络抖动后这首歌直到刷新页面都没有歌词
          cache.delete(songId);
          return "";
        });
      cache.set(songId, p);
    }
    p.then((lyrics) => alive && setState({ key: track.key, lyrics, loading: false }));
    return () => {
      alive = false;
    };
  }, [track]);
  return state.key === track?.key ? { lyrics: state.lyrics, loading: state.loading } : { lyrics: "", loading: !!track?.songId };
}
