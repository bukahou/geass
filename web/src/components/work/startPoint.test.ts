import { describe, expect, it } from "vitest";
import type { Episode, MyMediaState, ProgressResult } from "@/api/v2/generated/model";
import { knowsStart, rememberSaved, startPointOf } from "./startPoint";

const eps = (n: number): Episode[] => Array.from({ length: n }, (_, i) => ({ num: i + 1, url: "x" }));
const at = (episodes: number, myState?: MyMediaState, picked?: number) => {
  const p = startPointOf({ episodes: eps(episodes), myState }, picked);
  return { ep: p.current?.num, from: p.startAt ?? 0, label: [p.resumeEp, p.resumeAt] };
};

describe("从哪开始放照后端给的", () => {
  it.each([
    ["没看过 / 看完: 从头", 12, { resumeEpisode: 1, resumeSeconds: 0 }, { ep: 1, from: 0, label: [undefined, undefined] }],
    ["多集看到一半", 12, { resumeEpisode: 3, resumeSeconds: 500 }, { ep: 3, from: 500, label: [3, 500] }],
    ["多集看第 1 集看到一半", 12, { resumeEpisode: 1, resumeSeconds: 500 }, { ep: 1, from: 500, label: [1, 500] }],
    ["刚跳到第 3 集, 还没有秒数: 从那一集开头", 12, { resumeEpisode: 3, resumeSeconds: 0 }, { ep: 3, from: 0, label: [3, undefined] }],
    ["单集看了一点: 不说第几集", 1, { resumeEpisode: 1, resumeSeconds: 600 }, { ep: 1, from: 600, label: [undefined, 600] }],
  ])("%s", (_, n, state, want) => expect(at(n, state)).toEqual(want));

  it("网址点名了哪一集, 就从那一集自己上次的位置放", () => {
    const state = { resumeEpisode: 3, resumeSeconds: 500 };
    const half = { isCompleted: false, watchedSeconds: 700, progressPercent: 50, resumeSeconds: 700 };
    const done = { isCompleted: true, watchedSeconds: 1400, progressPercent: 98, resumeSeconds: 0 };
    const episodes = eps(12).map((e) => ({ ...e, myProgress: e.num === 5 ? half : e.num === 6 ? done : undefined }));
    const from = (picked: number, saved?: ReadonlyMap<number, ProgressResult>) => startPointOf({ episodes, myState: state }, picked, saved).startAt ?? 0;
    expect(from(3)).toBe(500); // 上次看的那一集 (这一集自己的记录没带时看 myState)
    expect(from(5)).toBe(700); // 看到一半
    expect(from(6)).toBe(0); // 看完了
    expect(from(7)).toBe(0); // 没看过
  });

  it("同一页里换出去又换回来: 用后来报进度时后端答的位置, 不用打开页面时的那一份", () => {
    const state = { resumeEpisode: 3, resumeSeconds: 500 };
    const saved = new Map<number, ProgressResult>([[3, { progressPercent: 60, isCompleted: false, resumeSeconds: 860 }], [4, { progressPercent: 99, isCompleted: true, resumeSeconds: 0 }]]);
    const from = (picked: number) => startPointOf({ episodes: eps(12), myState: state }, picked, saved).startAt ?? 0;
    expect([from(3), from(4), from(5)]).toEqual([860, 0, 0]);
  });

  it("后端没说从哪放时, 点哪一集都从头 (这时也不上报)", () => {
    const episodes = eps(3).map((e) => ({ ...e, myProgress: { isCompleted: false, watchedSeconds: 700, progressPercent: 50, resumeSeconds: 700 } }));
    expect(startPointOf({ episodes, myState: { progressUnavailable: true } }, 2).startAt).toBeUndefined();
  });

  it("⛔ 不拿旧字段自己判: 只有旧字段 (旧版后端) 时从头放, 而且不上报", () => {
    const old: MyMediaState = { episode: 3, watchedSeconds: 500, isCompleted: false, progressPercent: 30 };
    expect(at(12, old)).toEqual({ ep: 1, from: 0, label: [undefined, undefined] });
    expect(knowsStart(old)).toBe(false);
  });

  it("只有后端说了从哪放才上报: 0 秒也算说了; 访客、取不到时不算", () => {
    expect(knowsStart({ resumeEpisode: 1, resumeSeconds: 0 })).toBe(true);
    expect(knowsStart({ progressUnavailable: true })).toBe(false);
    expect(knowsStart({ canFavorite: true })).toBe(false);
    expect(knowsStart(undefined)).toBe(false);
  });

  it("没有可放的集", () => {
    expect(startPointOf({ episodes: [], myState: undefined }).current).toBeUndefined();
  });

  it("回答里没有「下次从第几秒放」(对方是旧版本): 不记, 接着用手里有的", () => {
    const known = rememberSaved(new Map(), 4, { progressPercent: 50, isCompleted: false, resumeSeconds: 700 });
    expect(rememberSaved(known, 4, { progressPercent: 52, isCompleted: false })).toBe(known);
    const episodes = eps(6).map((e) => ({ ...e, myProgress: e.num === 5 ? { isCompleted: false, watchedSeconds: 700, progressPercent: 50, resumeSeconds: 700 } : undefined }));
    const saved = rememberSaved(new Map(), 5, { progressPercent: 55, isCompleted: false });
    expect(startPointOf({ episodes, myState: { resumeEpisode: 3, resumeSeconds: 10 } }, 5, saved).startAt).toBe(700);
    // 单集作品不带集号
    expect([...rememberSaved(new Map(), undefined, { progressPercent: 1, isCompleted: false, resumeSeconds: 9 }).keys()]).toEqual([1]);
  });
});
