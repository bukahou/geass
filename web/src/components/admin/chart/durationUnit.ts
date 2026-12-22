/**
 * 柱图用什么单位 —— 有一根超过 10 小时就整张图用小时, 否则用分钟。
 * ⭐ 纵轴、副标题、提示层、表格都用同一个单位, 从这里取。
 */
import type { ColumnRow } from "./columnLayout";

export interface DurationUnit {
  name: string;
  /** 一个单位是多少秒 */
  seconds: number;
  /** 纵轴上限可以取的「整」数, 从小到大; 都能对半分成好读的数 */
  axisSteps: readonly number[];
  /** 不带单位的数 (表格里用, 单位在表头) */
  number: (seconds: number) => string;
  text: (seconds: number) => string;
}

/** digits: 保留几位小数。大于 0 但四舍五入后是 0 的写「不到 …」, 免得和真的 0 分不清 */
function makeUnit(name: string, seconds: number, digits: number, axisSteps: readonly number[]): DurationUnit {
  const smallest = 10 ** -digits;
  const number = (sec: number) => {
    const value = sec / seconds;
    if (value > 0 && value < smallest) return `不到 ${smallest}`;
    return value.toLocaleString("zh-CN", { maximumFractionDigits: digits });
  };
  return { name, seconds, axisSteps, number, text: (sec) => `${number(sec)} ${name}` };
}

export const MINUTES = makeUnit("分钟", 60, 0, [5, 10, 15, 20, 30, 40, 60, 80, 120, 160, 240, 320, 480, 600]);
export const HOURS = makeUnit("小时", 3600, 1, [12, 16, 20, 24, 32, 40, 60, 80]);

const SWITCH_SECONDS = 10 * 3600;

export function durationUnit(rows: ColumnRow[]): DurationUnit {
  return rows.some((r) => r.seconds.reduce((a, b) => a + b, 0) > SWITCH_SECONDS) ? HOURS : MINUTES;
}
