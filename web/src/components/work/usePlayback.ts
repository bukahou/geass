"use client";

/**
 * 作品页的播放状态 —— 在网址里 (?play=1&ep=3): 分享出去对方打开就是同一集; 换集用 replace, 后退回详情。
 *
 * ⭐ 当前集: 网址指定的 → 后端说的那一集 → 第一集; 从第几秒开始也由后端说 (见 startPoint)。
 * ⭐ 后端没说从哪放 (访客 / 进度这次取不到): 从头放、不上报 —— ⛔ 照常上报会用从头播放的位置覆盖真实进度。
 */
import { useCallback } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type { Episode, MediaDetail } from "@/api/v2/generated/model";
import { knowsStart, startPointOf, type StartPoint } from "./startPoint";
import type { PlaybackTarget } from "./usePlaybackReporter";

export interface Playback extends StartPoint {
  playing: boolean;
  multi: boolean;
  next?: Episode;
  /** 播放器要上报到哪; null = 这次不上报 */
  target: PlaybackTarget | null;
  play: (num?: number) => void;
  /** 收起播放器, 回到头图 */
  stop: () => void;
}

export function usePlayback(detail: MediaDetail): Playback {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const { card, episodes, myState } = detail;
  const multi = episodes.length > 1;
  const playing = params.get("play") === "1" && episodes.length > 0;
  const start = startPointOf(detail, Number(params.get("ep")));
  const { current } = start;
  const next = current ? episodes.find((e) => e.num > current.num) : undefined;

  const go = useCallback(
    (q: string) => {
      // replace: 换集不该堆历史 (后退应回到详情而不是上一集)
      router.replace(q ? `${pathname}?${q}` : pathname, { scroll: false });
      window.scrollTo({ top: 0 });
    },
    [router, pathname],
  );
  const play = useCallback(
    (num?: number) => {
      const q = new URLSearchParams({ play: "1" });
      const ep = num ?? current?.num;
      if (multi && ep !== undefined) q.set("ep", String(ep));
      go(q.toString());
    },
    [go, multi, current?.num],
  );
  const stop = useCallback(() => go(""), [go]);

  return {
    ...start,
    playing,
    multi,
    next,
    target: !knowsStart(myState) || !current ? null : { mediaType: card.mediaType, mediaId: card.mediaId, episode: multi ? current.num : undefined },
    play,
    stop,
  };
}
