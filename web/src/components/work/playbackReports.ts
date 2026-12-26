/**
 * 播放记录怎么发 —— 「开始播放」与「看到哪了」两种上报都从这里走 (什么时候报见 usePlaybackReporter)。
 *
 * ⭐ 播放中的上报失败就算了: 下一次会带着更新的位置。离开时的那一次 (离开页面 / 换集 / 切走标签页) 没有下一次,
 *   所以没连上或服务端出错时隔一小会儿再发【一次】。
 * ⛔ 再发的那一次不能把新的盖回旧的:
 *   - 这一集在这期间又报过 (又接着看了) ⇒ 不发
 *   - 隔得太久 (页面被系统冻住过)、换了账号 ⇒ 不发: 这期间可能已经在别处看过
 *   - 这期间开始看别的了 ⇒ 照发, 再说一声「现在在看的是那一个」: 后端按最近一次上报排「接着看」, 不说的话旧的会排到前面
 * ⚠️ 标签页关掉之后脚本已经不在, 那一次没发成就救不回来。
 */
import { isTransient } from "@/api/core/error";
import type { MediaType, ProgressResult } from "@/api/v2/generated/model";

export interface PlaybackTarget {
  mediaType: MediaType;
  mediaId: number;
  /** 多集作品才带; 单集 (电影) 省略 */
  episode?: number;
}

export interface PlaybackPosition extends PlaybackTarget {
  watchedSeconds: number;
  totalSeconds: number;
}

export interface PlaybackRequests {
  started: (target: PlaybackTarget) => Promise<unknown>;
  /** leaving = 页面可能马上就没了, 要用关掉页面也会发完的方式发 */
  progress: (position: PlaybackPosition, leaving: boolean) => Promise<ProgressResult>;
  /** 现在登录的是谁 */
  account: () => string | undefined;
  now: () => number;
}

/** 隔多久再发 */
export const RETRY_AFTER_MS = 3_000;
/** 比预定的时刻晚这么多就不发了 (后台标签页的定时器会晚一两秒, 不算) */
export const RETRY_LATE_MS = 10_000;

const keyOf = (t: PlaybackTarget) => `${t.mediaType}-${t.mediaId}-${t.episode ?? 1}`;

export function createPlaybackReports(requests: PlaybackRequests) {
  /** 每一集最近一次上报是第几次 */
  const latest = new Map<string, number>();
  let count = 0;
  /** 最近一次上报的是哪一集 */
  let current: PlaybackTarget | null = null;

  function mark(target: PlaybackTarget): number {
    current = target;
    latest.set(keyOf(target), ++count);
    return count;
  }

  async function retry(position: PlaybackPosition, answered: (result: ProgressResult) => void) {
    answered(await requests.progress(position, true));
    if (current && keyOf(current) !== keyOf(position)) await requests.started(current);
  }

  return {
    started({ mediaType, mediaId, episode }: PlaybackTarget) {
      const target = { mediaType, mediaId, episode };
      mark(target);
      requests.started(target).catch(() => {});
    },

    /** @param saved 写成了, 后端答的「看完没有、下次从第几秒放」 */
    progress(position: PlaybackPosition, leaving = false, saved?: (result: ProgressResult) => void) {
      const { mediaType, mediaId, episode } = position;
      const nth = mark({ mediaType, mediaId, episode });
      const account = requests.account();
      const answered = (result: ProgressResult) => {
        // 同一集后来又报过: 以后来那一次的回答为准
        if (latest.get(keyOf(position)) === nth) saved?.(result);
      };
      requests.progress(position, leaving).then(answered, (error: unknown) => {
        if (!leaving || !isTransient(error)) return;
        const due = requests.now() + RETRY_AFTER_MS;
        setTimeout(() => {
          if (latest.get(keyOf(position)) !== nth || requests.now() > due + RETRY_LATE_MS || requests.account() !== account) return;
          retry(position, answered).catch(() => {});
        }, RETRY_AFTER_MS);
      });
    },
  };
}
