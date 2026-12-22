/**
 * 柱图的几何 —— 纯计算, 与画法分开。纵轴从 0 开始, 只有一条轴, 单位由 durationUnit 定。
 */
import type { DurationUnit } from "./durationUnit";

export interface ColumnRow {
  /** 横轴标签 */
  tick: string;
  /** 提示层与表格里的名字 */
  title: string;
  /** 每个序列的时长 (秒), 顺序与 series 一致 */
  seconds: number[];
}

export interface Segment {
  series: number;
  x: number;
  y: number;
  width: number;
  height: number;
  /** 最上面一段的数据端是圆角 */
  top: boolean;
}

export interface Column {
  /** 这一根占的整条格子 (悬停范围比柱子宽) */
  x: number;
  center: number;
  /** 这一根一共多少秒 */
  total: number;
  segments: Segment[];
  tick: string | null;
}

export interface ColumnLayout {
  /** 画图区: 左边留给纵轴数字 */
  left: number;
  top: number;
  bottom: number;
  bandWidth: number;
  gridlines: { y: number; label: string | null }[];
  columns: Column[];
  /** 最高的那一根 (全是 0 时没有) */
  peak: { index: number; x: number; y: number } | null;
}

const TOP = 18;
const BOTTOM = 24;
const GAP = 2; // 叠在一起的两段之间留的缝
const MAX_COLUMN = 24;
const DIGIT = 7; // 纵轴数字一个字符的大致宽度

/** 超过单位自己那几档以后, 按数量级取 */
const LARGE_STEPS = [1, 1.2, 1.6, 2, 2.4, 3, 4, 5, 6, 8, 10];

/** 纵轴的上限 (v 与返回值都以 unit 计): 不小于 v 的「整」数 */
export function axisMax(v: number, unit: DurationUnit): number {
  const small = unit.axisSteps.find((s) => s >= v);
  if (small !== undefined) return small;
  const pow = 10 ** Math.floor(Math.log10(v));
  return Math.round(LARGE_STEPS.find((s) => s * pow >= v)! * pow);
}

export function layoutColumns(rows: ColumnRow[], width: number, height: number, unit: DurationUnit, tickEvery?: number): ColumnLayout {
  const totals = rows.map((r) => r.seconds.reduce((a, b) => a + b, 0));
  const max = axisMax(Math.max(1, ...totals.map((t) => t / unit.seconds)), unit);
  const left = Math.max(34, 12 + max.toLocaleString("zh-CN").length * DIGIT);
  const bottom = height - BOTTOM;
  const plot = bottom - TOP;
  const y = (value: number) => TOP + plot - (value / max) * plot;
  const yOf = (seconds: number) => y(seconds / unit.seconds);
  const bandWidth = (width - left - 4) / Math.max(1, rows.length);
  const columnWidth = Math.min(MAX_COLUMN, Math.max(3, bandWidth * 0.62));
  // 标签从最后一根 (今天) 往回数, 保证今天一定有标签
  const every = tickEvery ?? Math.max(1, Math.ceil(rows.length / (width < 520 ? 5 : 10)));

  const columns = rows.map((row, i): Column => {
    const x = left + bandWidth * i;
    const center = x + bandWidth / 2;
    const drawn = row.seconds.map((value, series) => ({ value, series })).filter((v) => v.value > 0);
    let base = 0;
    const segments = drawn.map(({ value, series }, n): Segment => {
      const top = yOf(base + value);
      const segment = { series, x: center - columnWidth / 2, y: top, width: columnWidth, height: Math.max(1.5, yOf(base) - top - (n > 0 ? GAP : 0)), top: n === drawn.length - 1 };
      base += value;
      return segment;
    });
    return { x, center, total: totals[i], segments, tick: (rows.length - 1 - i) % every === 0 ? row.tick : null };
  });

  const highest = totals.reduce((best, v, i) => (v > totals[best] ? i : best), 0);
  return {
    left,
    top: TOP,
    bottom,
    bandWidth,
    gridlines: [0, 1, 2, 3, 4].map((i) => ({ y: y((max / 4) * i), label: i % 2 === 0 ? ((max / 4) * i).toLocaleString("zh-CN") : null })),
    columns,
    peak: totals[highest] > 0 ? { index: highest, x: Math.min(Math.max(columns[highest].center, left + 30), width - 34), y: yOf(totals[highest]) - 6 } : null,
  };
}

/** 横坐标落在第几根 (画图区外取最近的一根) */
export function columnAt(layout: ColumnLayout, x: number): number {
  return Math.min(layout.columns.length - 1, Math.max(0, Math.floor((x - layout.left) / layout.bandWidth)));
}
