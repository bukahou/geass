import { describe, expect, it } from "vitest";
import { displayName } from "@/components/desk/displayName";
import { clockText, episodeLabel, formatDuration, formatInfoValue, formatReleaseDate, formatSeason } from "./format";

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

describe("episodeLabel / clockText", () => {
  it("集号补两位", () => {
    expect(episodeLabel(3)).toBe("03");
    expect(episodeLabel(12)).toBe("12");
  });
  it("续播位置: 不到一小时只写分秒, 超过一小时带小时", () => {
    expect(clockText(760)).toBe("12:40");
    expect(clockText(3723)).toBe("1:02:03");
    expect(clockText(-3)).toBe("0:00");
  });
});

describe("formatSeason", () => {
  it("年份 + 季名; 认不出的原样", () => {
    expect(formatSeason("2023-summer", t)).toBe('season.format{"y":2023,"s":"season.summer"}');
    expect(formatSeason("2023夏", t)).toBe("2023夏");
  });
});

describe("displayName", () => {
  it("按界面语言显示地区 / 语言; 坏代码原样显示而不是抛错", () => {
    expect(displayName("JP", "region", "zh")).toBe("日本");
    expect(displayName("ja", "language", "zh")).toBe("日语");
    expect(displayName("not a code!", "region", "zh")).toBe("not a code!");
  });
});

describe("formatInfoValue", () => {
  const o = { t, locale: "zh", count: (n: number) => `${n} 集` };
  it("各 kind 的读法", () => {
    expect(formatInfoValue("date", "2016-07-01", o)).toBe('date.ymd{"y":2016,"m":7,"d":1}');
    expect(formatInfoValue("minutes", "42", o)).toBe('duration.m{"m":42}');
    expect(formatInfoValue("count", "28", o)).toBe("28 集");
    expect(formatInfoValue("rating", "8.5", o)).toBe("8.5");
    expect(formatInfoValue("region", "CN", o)).toBe("中国");
    expect(formatInfoValue("text", "Madhouse", o)).toBe("Madhouse");
    expect(formatInfoValue("link", "tt5311514", o)).toBe("tt5311514");
  });
  it("count 没给单位时原样", () => {
    expect(formatInfoValue("count", "2", { t, locale: "zh" })).toBe("2");
  });
});
