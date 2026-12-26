import { AxiosError, CanceledError, type AxiosResponse } from "axios";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, isTransient } from "@/api/core/error";
import { RETRY_AFTER_MS, RETRY_LATE_MS, createPlaybackReports, type PlaybackPosition } from "./playbackReports";

const OFFLINE = new AxiosError("Network Error", "ERR_NETWORK");
const failed = (status: number) => new ApiError({ code: "x", message: "x" }, status);
const ep = (episode: number, watchedSeconds: number, mediaId = 7): PlaybackPosition => ({ mediaType: "anime", mediaId, episode, watchedSeconds, totalSeconds: 1400 });

/** fail: 依次决定每次进度上报的结果, 用完之后都成功 */
function setup(...fail: unknown[]) {
  const sent: string[] = [];
  let account: string | undefined = "a";
  const reports = createPlaybackReports({
    started: async (t) => void sent.push(`开始 ${t.mediaId}-${t.episode}`),
    progress: async (p, leaving) => {
      sent.push(`${p.mediaId}-${p.episode} 到 ${p.watchedSeconds}${leaving ? " 离开" : ""}`);
      const error = fail.shift();
      if (error) throw error;
      return { progressPercent: 0, isCompleted: false, resumeSeconds: p.watchedSeconds };
    },
    account: () => account,
    now: Date.now,
  });
  return { sent, reports, signInAs: (id?: string) => (account = id) };
}
/** 过这么久 (让排着的定时器与请求都走完) */
const pass = (ms = RETRY_AFTER_MS) => vi.advanceTimersByTimeAsync(ms);

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

describe("离开时那一次上报没成", () => {
  it("断网、5xx: 隔一小会儿原样再发一次, 只一次", async () => {
    for (const error of [OFFLINE, failed(503), new AxiosError("bad", "ERR_BAD_RESPONSE", undefined, undefined, { status: 502 } as AxiosResponse)]) {
      const { sent, reports } = setup(error, OFFLINE);
      reports.progress(ep(1, 600), true);
      await pass(RETRY_AFTER_MS - 1);
      expect(sent).toEqual(["7-1 到 600 离开"]);
      await pass(1);
      expect(sent).toEqual(["7-1 到 600 离开", "7-1 到 600 离开"]);
      await pass(60_000);
      expect(sent).toHaveLength(2);
    }
  });

  it("4xx: 不再发; 成功的: 不再发", async () => {
    for (const error of [failed(400), failed(401), failed(403), failed(429), new Error("Session expired"), undefined]) {
      const { sent, reports } = setup(error);
      reports.progress(ep(1, 600), true);
      await pass(60_000);
      expect(sent, String(error)).toHaveLength(1);
    }
  });

  it("播放中的上报没成: 不再发, 下一次会带着新的位置", async () => {
    const { sent, reports } = setup(OFFLINE);
    reports.progress(ep(1, 600));
    await pass(60_000);
    expect(sent).toEqual(["7-1 到 600"]);
  });

  it("这一集在这期间又报过 (回来接着看): 不发, 不把新的盖回旧的", async () => {
    for (const again of ["started", "progress"] as const) {
      const { sent, reports } = setup(OFFLINE);
      reports.progress(ep(1, 600), true);
      await pass(1000);
      if (again === "started") reports.started(ep(1, 0));
      else reports.progress(ep(1, 640));
      await pass(60_000);
      expect(sent, again).toHaveLength(2);
      expect(sent[1]).toBe(again === "started" ? "开始 7-1" : "7-1 到 640");
    }
  });

  it("换到下一集: 上一集照样补上, 再说一声现在在看的是下一集", async () => {
    const { sent, reports } = setup(OFFLINE);
    reports.progress(ep(1, 1390), true);
    reports.started(ep(2, 0));
    await pass();
    expect(sent).toEqual(["7-1 到 1390 离开", "开始 7-2", "7-1 到 1390 离开", "开始 7-2"]);
  });

  it("换到下一集, 但补发也没成: 不用再说一声", async () => {
    const { sent, reports } = setup(OFFLINE, OFFLINE);
    reports.progress(ep(1, 1390), true);
    reports.started(ep(2, 0));
    await pass(60_000);
    expect(sent).toEqual(["7-1 到 1390 离开", "开始 7-2", "7-1 到 1390 离开"]);
  });

  it("换了账号: 不发, 免得记到别人名下", async () => {
    const { sent, reports, signInAs } = setup(OFFLINE);
    reports.progress(ep(1, 600), true);
    await pass(1000);
    signInAs("b");
    await pass(60_000);
    expect(sent).toHaveLength(1);
  });

  it("页面被冻住很久才醒: 不发, 这期间可能已经在别处看过", async () => {
    const { sent, reports } = setup(OFFLINE);
    reports.progress(ep(1, 600), true);
    await vi.advanceTimersByTimeAsync(0);
    vi.setSystemTime(Date.now() + RETRY_AFTER_MS + RETRY_LATE_MS + 1);
    await pass();
    expect(sent).toHaveLength(1);
  });
});

describe("isTransient", () => {
  it("取消的请求不算没连上", () => {
    expect(isTransient(new CanceledError())).toBe(false);
    expect(isTransient(new AxiosError("timeout", "ECONNABORTED"))).toBe(true);
    expect(isTransient(new ApiError({ code: "internal", message: "x" }))).toBe(false);
  });
});

describe("报上去之后后端答的位置", () => {
  it("写成了就告诉调用方; 没写成不说, 补发成了再说", async () => {
    const heard: number[] = [];
    const { reports } = setup(undefined, OFFLINE);
    const answer = (r: { resumeSeconds?: number }) => heard.push(r.resumeSeconds ?? -1);
    reports.progress(ep(1, 100), false, answer);
    await pass(0);
    expect(heard).toEqual([100]);
    reports.progress(ep(1, 110), true, answer);
    await pass(0);
    expect(heard).toEqual([100]);
    await pass();
    expect(heard).toEqual([100, 110]);
  });

  it("先报的后回来: 不拿旧的盖新的; 别的集各说各的", async () => {
    const waiting: (() => void)[] = [];
    const heard: string[] = [];
    const reports = createPlaybackReports({
      started: async () => {},
      progress: (p) => new Promise((resolve) => waiting.push(() => resolve({ progressPercent: 0, isCompleted: false, resumeSeconds: p.watchedSeconds }))),
      account: () => "a",
      now: Date.now,
    });
    const report = (episode: number, seconds: number) => reports.progress(ep(episode, seconds), false, (r) => heard.push(`${episode}:${r.resumeSeconds}`));
    report(1, 100);
    report(1, 110);
    report(2, 5);
    waiting.reverse().forEach((go) => go());
    await pass(0);
    expect(heard.sort()).toEqual(["1:110", "2:5"]);
  });
});
