import { describe, expect, it } from "vitest";
import { isFresh, mapSeed } from "./seed";

const MINUTE = 60 * 1000;

describe("网页里带的那份还能不能直接用", () => {
  it("几分钟内的直接用, 放久了要在后台换", () => {
    expect(isFresh({ takenAt: 0 }, 6 * MINUTE)).toBe(true);
    expect(isFresh({ takenAt: 0 }, 11 * MINUTE)).toBe(false);
  });

  it("本机的钟慢了 (取的时刻在将来) 也算新的", () => {
    expect(isFresh({ takenAt: 60 * MINUTE }, 0)).toBe(true);
  });
});

describe("换个形状", () => {
  it("时刻不变; 没带的还是没带", () => {
    expect(mapSeed({ data: ["a"], takenAt: 7 }, (x) => x.length)).toEqual({ data: 1, takenAt: 7 });
    expect(mapSeed(undefined, () => 1)).toBeUndefined();
  });
});
