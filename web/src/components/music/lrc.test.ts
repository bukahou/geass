import { describe, expect, it } from "vitest";
import { activeLine, parseLrc } from "./lrc";

describe("parseLrc", () => {
  it("一行多个时间戳拆成多行并按时间排序; 元信息行与空时间戳行不出行", () => {
    const { lines, timed } = parseLrc("[ti:歌名]\n[00:12.00][01:30.50]副歌\n[00:05.1]第一句\n[02:57.86]");
    expect(timed).toBe(true);
    expect(lines).toEqual([
      { time: 5.1, text: "第一句" },
      { time: 12, text: "副歌" },
      { time: 90.5, text: "副歌" },
    ]);
  });

  it("时间轴歌词里夹着的无时间行跟随上一行, 不丢", () => {
    const { lines } = parseLrc("[00:10.00]上一句\n没有时间的一句\n[00:20.00]下一句");
    expect(lines.map((l) => l.text)).toEqual(["上一句", "没有时间的一句", "下一句"]);
    expect(lines[1].time).toBeGreaterThan(10);
    expect(lines[1].time).toBeLessThan(20);
  });

  it("整段没有时间戳时按纯文本返回, 不假装能滚动", () => {
    const { lines, timed } = parseLrc("第一行\n\n第二行");
    expect(timed).toBe(false);
    expect(lines).toEqual([
      { time: null, text: "第一行" },
      { time: null, text: "第二行" },
    ]);
  });
});

describe("activeLine", () => {
  const lines = [
    { time: 5, text: "a" },
    { time: 12, text: "b" },
    { time: 90, text: "c" },
  ];
  it("取最后一个 time ≤ now 的行, 还没到第一句时为 -1", () => {
    expect(activeLine(lines, 0)).toBe(-1);
    expect(activeLine(lines, 5)).toBe(0);
    expect(activeLine(lines, 89.9)).toBe(1);
    expect(activeLine(lines, 1000)).toBe(2);
  });
});
