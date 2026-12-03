"use client";

/**
 * 作品页的播放状态 —— 在网址里 (?play=1&ep=3): 分享出去对方打开就是同一集; 换集用 replace, 后退回详情。
 *
 * ⭐ 当前集: 网址指定的 → 上次看到的 → 第一集。
 * ⭐ 续播: 只有"正要播的就是上次那一集且没看完"才从上次的位置开始。
 * ⭐ 进度这次取不到 (progressUnavailable): 不续播、不上报 —— ⛔ 照常上报会用从头播放的位置覆盖真实进度。
 */
import { useCallback } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type { Episode, MediaDetail } from "@/api/v2/generated/model";
import type { PlaybackTarget } from "./usePlaybackReporter";

export interface Playback {
  playing: boolean;
  multi: boolean;
  current?: Episode;
  next?: Episode;
  /** 上次看到、还没看完的那一集 (没有记录 / 访客 / 已看完为 undefined) */
  resumeEp?: number;
  /** 续播位置 (秒); 没有可续的为 undefined */
  resumeAt?: number;
  /** 播放器要上报到哪; null = 这次不上报 */
  target: PlaybackTarget | null;
  /** 播放器从哪一秒开始 */
  startAt?: number;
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
  const epParam = Number(params.get("ep"));
  const resumable = !!myState && !myState.isCompleted && !myState.progressUnavailable && (!!myState.watchedSeconds || (multi && (myState.episode ?? 0) > 1));
  const resumeEp = resumable && multi ? myState?.episode : undefined;
  const current = episodes.find((e) => e.num === epParam) ?? episodes.find((e) => e.num === resumeEp) ?? episodes[0];
  const next = current ? episodes.find((e) => e.num > current.num) : undefined;
  const resumeAt = resumable && myState?.watchedSeconds ? myState.watchedSeconds : undefined;
  const unavailable = !!myState?.progressUnavailable;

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
    playing,
    multi,
    current,
    next,
    resumeEp,
    resumeAt,
    target: unavailable || !current ? null : { mediaType: card.mediaType, mediaId: card.mediaId, episode: multi ? current.num : undefined },
    startAt: !unavailable && resumeAt && (!multi || current?.num === resumeEp) ? resumeAt : undefined,
    play,
    stop,
  };
}
