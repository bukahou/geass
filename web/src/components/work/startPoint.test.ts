import { describe, expect, it } from "vitest";
import type { Episode, MyMediaState } from "@/api/v2/generated/model";
import { knowsStart, startPointOf } from "./startPoint";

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

  it("网址点名了别的集: 放那一集, 从头; 点名的就是上次那一集: 接着放", () => {
    const state = { resumeEpisode: 3, resumeSeconds: 500 };
    expect(at(12, state, 5)).toMatchObject({ ep: 5, from: 0 });
    expect(at(12, state, 3)).toMatchObject({ ep: 3, from: 500 });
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
});
