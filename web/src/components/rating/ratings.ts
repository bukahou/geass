/**
 * 「我的评分」全站一份: 作品页与全屏播放看到、改动的是同一个数。
 *
 * ⭐ 按作品分开存: 放到下一集就读下一集的, 晚回来的结果也只落在它自己那一集上。
 * ⭐ 点下去立刻变, 存不成再改回 (请求怎么发见 api/core/latestWrite)。
 * ⭐ 能不能打分、有几颗星、哪几颗带说明都来自作品详情的 myState, 这里不写规则。
 * ⚠️ 读到的详情可能比刚打的分旧 (先发出去、后回来), 所以读之前要记下时刻 (readStart), 收下时比一比。
 */
import { create } from "zustand";
import { latestWrite, type LatestWrite } from "@/api/core/latestWrite";
import { clearRating, setRating } from "@/api/v2/generated/me/me";
import type { MediaType, MyMediaState, RatingLevel, VoiceType } from "@/api/v2/generated/model";
import { useAuthStore } from "@/store/authStore";

export interface WorkRating {
  /** 每一颗星 (从低到高) 与它的说明 */
  levels: RatingLevel[];
  /** 打了几星; 0 = 没打 */
  stars: number;
  /** 音声的哪个库 (说明里的量词跟着它) */
  voiceType?: VoiceType;
}

export interface RatingRequests {
  set: (mediaType: MediaType, id: number, stars: number) => Promise<unknown>;
  clear: (mediaType: MediaType, id: number) => Promise<unknown>;
}

/** 存完之后的结果: 存住的星数 (0 = 清掉了), 或者没存成 */
export type RatingOutcome = { saved: number } | { failed: true };

interface Pending {
  write: LatestWrite<number>;
  /** 最后一次在这里改动 (或改动落定) 的时刻 */
  changedAt: number;
  done?: (outcome: RatingOutcome) => void;
}

const keyOf = (mediaType: MediaType, id: number) => `${mediaType}-${id}`;

export function createRatings(requests: RatingRequests) {
  const store = create<{ byWork: Record<string, WorkRating> }>()(() => ({ byWork: {} }));
  const pending = new Map<string, Pending>();
  // 每次改动加一的计数, 不用时钟: 同一毫秒里也分得出先后
  let clock = 0;

  const shown = (key: string): WorkRating | undefined => store.getState().byWork[key];
  const show = (key: string, rating: WorkRating) => store.setState((st) => ({ byWork: { ...st.byWork, [key]: rating } }));

  function pendingOf(mediaType: MediaType, id: number, stars: number): Pending {
    const key = keyOf(mediaType, id);
    const have = pending.get(key);
    if (have) return have;
    const settle = (stars: number, outcome: RatingOutcome) => {
      p.changedAt = ++clock;
      const now = shown(key);
      if (now) show(key, { ...now, stars });
      p.done?.(outcome);
    };
    const p: Pending = {
      changedAt: 0,
      write: latestWrite(stars, (n) => (n ? requests.set(mediaType, id, n) : requests.clear(mediaType, id)), {
        saved: (n) => settle(n, { saved: n }),
        failed: (back) => settle(back, { failed: true }),
      }),
    };
    pending.set(key, p);
    return p;
  }

  return {
    /** 订阅这部作品的评分; 不能打分、还没取到时没有 */
    useRating: (mediaType: MediaType, id: number): WorkRating | undefined => store((st) => st.byWork[keyOf(mediaType, id)]),
    get: (mediaType: MediaType, id: number): WorkRating | undefined => shown(keyOf(mediaType, id)),

    /** 去取详情之前调, 把返回值交给 accept */
    readStart: () => clock,

    /** 收下详情里的评分。读的期间这里改过的, 以这里的为准 */
    accept(mediaType: MediaType, id: number, myState: MyMediaState | undefined, readAt: number, voiceType?: VoiceType) {
      const key = keyOf(mediaType, id);
      // 不能打分、这次没取到、没给档位 (几颗星由档位定, 没有就画不出来): 手里有的不动, 没有的不显示
      if (!myState?.canRate || !myState.ratingLevels?.length) return;
      const p = pendingOf(mediaType, id, myState.myRating ?? 0);
      const newer = p.write.busy() || p.changedAt > readAt;
      const stars = newer ? (shown(key)?.stars ?? 0) : (myState.myRating ?? 0);
      if (!newer) p.write.sync(stars);
      show(key, { levels: myState.ratingLevels, stars, voiceType });
    },

    /** 打分 / 改分; 0 = 清掉。done 只在全部写完或没写成时调一次 */
    rate(mediaType: MediaType, id: number, stars: number, done: (outcome: RatingOutcome) => void) {
      const key = keyOf(mediaType, id);
      const now = shown(key);
      if (!now || now.stars === stars) return;
      const p = pendingOf(mediaType, id, now.stars);
      p.changedAt = ++clock;
      p.done = done;
      show(key, { ...now, stars });
      p.write.want(stars);
    },

    /** 换了账号: 手里的都是别人的 */
    reset() {
      pending.forEach((p) => p.write.stop());
      pending.clear();
      store.setState({ byWork: {} });
    },
  };
}

export const ratings = createRatings({
  set: (mediaType, id, stars) => setRating(mediaType, id, { stars }),
  clear: (mediaType, id) => clearRating(mediaType, id),
});

useAuthStore.subscribe((now, before) => {
  if (now.user?.id !== before.user?.id) ratings.reset();
});
