import { describe, expect, it } from "vitest";
import { axisMax, columnAt, layoutColumns, type ColumnRow } from "./columnLayout";
import { HOURS, MINUTES } from "./durationUnit";

/** 各序列看了几分钟 */
const row = (...minutes: number[]): ColumnRow => ({ tick: "t", title: "t", seconds: minutes.map((m) => m * 60) });

describe("柱图的几何", () => {
  it("纵轴上限: 不小于最大值, 且能四等分成整数", () => {
    for (const v of [1, 5, 6, 61, 480, 481, 1234, 8700, 99_999, 123_456]) {
      const max = axisMax(v, MINUTES);
      expect(max, String(v)).toBeGreaterThanOrEqual(v);
      expect(max, String(v)).toBeLessThanOrEqual(Math.max(5, v * 2.1));
      if (max >= 20) expect(max % 4, String(v)).toBe(0);
    }
  });

  it("用小时做单位时, 上限不小于最大值, 一半处的刻度也是整数", () => {
    for (const v of [10.1, 12, 13, 24.5, 79, 81, 130, 999]) {
      const max = axisMax(v, HOURS);
      expect(max, String(v)).toBeGreaterThanOrEqual(v);
      expect(max, String(v)).toBeLessThanOrEqual(v * 2.1);
      expect(max % 2, String(v)).toBe(0);
    }
    const l = layoutColumns([row(750), row(60)], 600, 220, HOURS);
    expect(l.gridlines.map((g) => g.label)).toEqual(["0", null, "8", null, "16"]);
    // 换单位只换刻度: 柱子之间的比例不变
    const [tall, short] = l.columns.map((c) => c.segments[0].height);
    expect(tall / short).toBeCloseTo(12.5);
  });

  it("柱高与数值成正比, 叠起来的两段之间留缝, 只有最上面一段是圆角", () => {
    const l = layoutColumns([row(30, 30), row(60, 0), row(0, 0)], 600, 220, MINUTES);
    const [stacked, single, empty] = l.columns;
    expect(stacked.segments.map((s) => s.top)).toEqual([false, true]);
    expect(stacked.segments[1].y).toBeCloseTo(single.segments[0].y);
    expect(stacked.segments[0].y - (stacked.segments[1].y + stacked.segments[1].height)).toBeCloseTo(2);
    expect(single.segments[0].y + single.segments[0].height).toBeCloseTo(l.bottom);
    expect(empty.segments).toEqual([]);
  });

  it("最后一根 (今天) 总有标签; 标签个数随宽度变", () => {
    const rows = Array.from({ length: 30 }, () => row(1));
    for (const width of [300, 1200]) {
      const ticks = layoutColumns(rows, width, 220, MINUTES).columns.filter((c) => c.tick !== null);
      expect(ticks.length).toBeLessThanOrEqual(width < 520 ? 5 : 10);
      expect(layoutColumns(rows, width, 220, MINUTES).columns.at(-1)!.tick).toBe("t");
    }
  });

  it("全是 0 时不标最高值, 也不除以 0", () => {
    const l = layoutColumns([row(0), row(0)], 400, 200, MINUTES);
    expect(l.peak).toBeNull();
    expect(l.gridlines.every((g) => Number.isFinite(g.y))).toBe(true);
  });

  it("位置 → 第几根: 画图区外取最近的一根", () => {
    const l = layoutColumns([row(1), row(2), row(3)], 400, 200, MINUTES);
    expect([0, l.columns[1].center, 10_000].map((x) => columnAt(l, x))).toEqual([0, 1, 2]);
  });
});
