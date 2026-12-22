import { describe, expect, it } from "vitest";
import { MINUTES, HOURS, durationUnit } from "./durationUnit";
import type { ColumnRow } from "./columnLayout";

const row = (...seconds: number[]): ColumnRow => ({ tick: "", title: "", seconds });

describe("柱图用什么单位", () => {
  it("有一根超过 10 小时就整张图用小时, 刚好 10 小时仍用分钟", () => {
    expect(durationUnit([])).toBe(MINUTES);
    expect(durationUnit([row(60, 60), row(36_000)])).toBe(MINUTES);
    expect(durationUnit([row(60), row(18_000, 18_001)])).toBe(HOURS);
  });

  it("分钟: 取整; 不到 1 分钟的说明白, 不写成 0", () => {
    expect([0, 20, 60, 90, 35_940].map(MINUTES.text)).toEqual(["0 分钟", "不到 1 分钟", "1 分钟", "2 分钟", "599 分钟"]);
    expect([0, 20, 90].map(MINUTES.number)).toEqual(["0", "不到 1", "2"]);
  });

  it("小时: 带一位小数; 不到 0.1 小时的说明白, 不写成 0", () => {
    expect([0, 120, 360, 45_000, 36_000, 3_600_000].map(HOURS.text)).toEqual(["0 小时", "不到 0.1 小时", "0.1 小时", "12.5 小时", "10 小时", "1,000 小时"]);
    expect([0, 120, 45_000].map(HOURS.number)).toEqual(["0", "不到 0.1", "12.5"]);
  });
});
