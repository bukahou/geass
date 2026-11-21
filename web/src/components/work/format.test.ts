import { describe, expect, it } from "vitest";
import { episodeLabel, formatDuration, formatReleaseDate } from "./format";

// 把翻译函数换成「键 + 参数」的回显, 只验格式逻辑
const t = (key: string, values?: Record<string, string | number>) => `${key}${values ? JSON.stringify(values) : ""}`;

describe("formatDuration", () => {
  it("小时与分钟", () => {
    expect(formatDuration(2 * 3600 + 42 * 60, t)).toBe('duration.hm{"h":2,"m":42}');
    expect(formatDuration(42 * 60, t)).toBe('duration.m{"m":42}');
  });
  it("四舍五入到分钟时进位到小时, 不出现「60 分」", () => {
    expect(formatDuration(2 * 3600 + 59 * 60 + 50, t)).toBe('duration.hm{"h":3,"m":0}');
    expect(formatDuration(59 * 60 + 40, t)).toBe('duration.hm{"h":1,"m":0}');
  });
  it("没有时长时为 null", () => {
    expect(formatDuration(undefined, t)).toBeNull();
    expect(formatDuration(0, t)).toBeNull();
  });
});

describe("formatReleaseDate", () => {
  it("按精度显示, 只知道年 / 月的不补成 1 日", () => {
    expect(formatReleaseDate("2024-07-05", t)).toBe('date.ymd{"y":2024,"m":7,"d":5}');
    expect(formatReleaseDate("2024-07", t)).toBe('date.ym{"y":2024,"m":7}');
    expect(formatReleaseDate("2024", t)).toBe('date.y{"y":2024}');
    expect(formatReleaseDate(undefined, t)).toBeNull();
  });
});

describe("episodeLabel", () => {
  it("集号补两位", () => {
    expect(episodeLabel(3)).toBe("03");
    expect(episodeLabel(12)).toBe("12");
  });
});
