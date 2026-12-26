import { describe, expect, it } from "vitest";
import type { MyMediaState } from "@/api/v2/generated/model";
import { createRatings, type RatingOutcome } from "./ratings";

const LEVELS = [{ stars: 1, note: "以后不再推荐这一集" }, { stars: 2, note: "以后不再推荐这一集" }, { stars: 3 }, { stars: 4 }, { stars: 5 }];
const state = (myRating?: number): MyMediaState => ({ canRate: true, ratingLevels: LEVELS, ...(myRating ? { myRating } : {}) });

/** 每个请求都停住, 由测试放行 */
function setup() {
  const sent: string[] = [];
  const gates: { ok: () => Promise<void>; fail: () => Promise<void> }[] = [];
  const settle = () => new Promise<void>((r) => setTimeout(r));
  const hold = (what: string) =>
    new Promise<void>((ok, no) => {
      sent.push(what);
      gates.push({ ok: () => (ok(), settle()), fail: () => (no(new Error("断网")), settle()) });
    });
  const r = createRatings({ set: (t, id, n) => hold(`${t} ${id} = ${n}`), clear: (t, id) => hold(`${t} ${id} 清掉`) });
  const outcomes: RatingOutcome[] = [];
  return { r, sent, gates, outcomes, done: (o: RatingOutcome) => outcomes.push(o), stars: (id: number) => r.get("voice", id)?.stars };
}

describe("我的评分: 全站一份", () => {
  it("点下去立刻变, 存住后告诉调用方", async () => {
    const { r, sent, gates, outcomes, done, stars } = setup();
    r.accept("voice", 1, state(), r.readStart());
    expect(stars(1)).toBe(0);
    r.rate("voice", 1, 4, done);
    expect(stars(1)).toBe(4);
    expect(outcomes).toEqual([]);
    await gates[0].ok();
    expect(sent).toEqual(["voice 1 = 4"]);
    expect(outcomes).toEqual([{ saved: 4 }]);
  });

  it("没存成: 改回原来的几星", async () => {
    const { r, gates, outcomes, done, stars } = setup();
    r.accept("voice", 1, state(3), r.readStart());
    r.rate("voice", 1, 5, done);
    await gates[0].fail();
    expect(stars(1)).toBe(3);
    expect(outcomes).toEqual([{ failed: true }]);
  });

  it("清掉走删除", async () => {
    const { r, sent, gates, outcomes, done, stars } = setup();
    r.accept("voice", 1, state(2), r.readStart());
    r.rate("voice", 1, 0, done);
    await gates[0].ok();
    expect(sent).toEqual(["voice 1 清掉"]);
    expect([stars(1), outcomes]).toEqual([0, [{ saved: 0 }]]);
  });

  it("各集分开: 上一集还没存完就切到下一集, 互不影响", async () => {
    const { r, sent, gates, done, stars } = setup();
    r.accept("voice", 1, state(), r.readStart());
    r.accept("voice", 2, state(5), r.readStart());
    r.rate("voice", 1, 2, done);
    expect(stars(2)).toBe(5);
    r.rate("voice", 2, 3, done);
    await gates[0].fail();
    expect([stars(1), stars(2)]).toEqual([0, 3]);
    expect(sent).toEqual(["voice 1 = 2", "voice 2 = 3"]);
  });

  it("晚回来的旧详情盖不掉刚打的分: 改动前、存的途中发出去的都算旧", async () => {
    const { r, gates, done, stars } = setup();
    r.accept("voice", 1, state(3), r.readStart());
    const before = r.readStart();
    r.rate("voice", 1, 5, done);
    const during = r.readStart();
    r.accept("voice", 1, state(3), before);
    expect(stars(1)).toBe(5);
    await gates[0].ok();
    r.accept("voice", 1, state(3), before);
    r.accept("voice", 1, state(3), during);
    expect(stars(1)).toBe(5);
    // 对照: 存完之后才发出去的, 以它为准 (别的设备上改过)
    r.accept("voice", 1, state(1), r.readStart());
    expect(stars(1)).toBe(1);
  });

  it("详情里这次没取到评分: 手里的不动; 不能打分、没给档位: 不显示", () => {
    const { r } = setup();
    r.accept("voice", 1, state(4), r.readStart());
    r.accept("voice", 1, {}, r.readStart());
    expect(r.get("voice", 1)?.stars).toBe(4);
    r.accept("movie", 1, { canRate: false }, r.readStart());
    r.accept("voice", 2, { canRate: true }, r.readStart());
    expect([r.get("movie", 1), r.get("voice", 2)]).toEqual([undefined, undefined]);
  });

  it("记着是音声的哪个库 (说明里的量词跟着它), 打分之后还在", async () => {
    const { r, gates, done } = setup();
    r.accept("voice", 1, state(), r.readStart(), "hanmai");
    r.rate("voice", 1, 1, done);
    await gates[0].ok();
    expect(r.get("voice", 1)).toMatchObject({ stars: 1, voiceType: "hanmai" });
  });

  it("换了账号: 清空, 排着的改动不再发 (否则会记到新账号名下)", async () => {
    const { r, sent, gates, outcomes, done, stars } = setup();
    r.accept("voice", 1, state(), r.readStart());
    r.rate("voice", 1, 4, done);
    r.rate("voice", 1, 5, done);
    r.reset();
    expect(stars(1)).toBeUndefined();
    await gates[0].ok();
    expect([sent, outcomes, stars(1)]).toEqual([["voice 1 = 4"], [], undefined]);
  });
});
