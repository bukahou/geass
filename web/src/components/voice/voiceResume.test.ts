import { describe, expect, it } from "vitest";
import { reportOf, resumeAtOf } from "./voiceResume";

describe("音声的续播与上报 (每集一条, 与视频的单集作品同一套判据)", () => {
  it("听过、没听完、取得到进度 ⇒ 从上次的位置接着放", () => {
    expect(resumeAtOf({ watchedSeconds: 900, isCompleted: false, progressPercent: 37.5 })).toBe(900);
  });
  it("没听过 / 听完了 / 停在 0 秒 / 进度这次取不到 ⇒ 从头放", () => {
    expect(resumeAtOf(undefined)).toBeUndefined();
    expect(resumeAtOf({ canFavorite: true })).toBeUndefined();
    expect(resumeAtOf({ watchedSeconds: 2390, isCompleted: true })).toBeUndefined();
    expect(resumeAtOf({ watchedSeconds: 0, isCompleted: false })).toBeUndefined();
    expect(resumeAtOf({ watchedSeconds: 900, progressUnavailable: true })).toBeUndefined();
  });
  it("上报目标: 音声 + 这一集的 id, 不带集号; 进度这次取不到就不报 (否则从头放的位置会盖掉真实进度)", () => {
    expect(reportOf(604, { watchedSeconds: 900 })).toEqual({ mediaType: "voice", mediaId: 604 });
    expect(reportOf(604, undefined)).toEqual({ mediaType: "voice", mediaId: 604 });
    expect(reportOf(604, { progressUnavailable: true })).toBeUndefined();
  });
});
