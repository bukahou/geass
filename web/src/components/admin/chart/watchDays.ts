/** 每天的观看时长 → 柱图的行: 公开片库 / 私密空间两个序列 (总览与观看两页共用) */
import type { AdminWatchDay } from "@/api/v2/generated/model";
import { monthDayText } from "../format";
import type { ColumnRow } from "./columnLayout";
import type { Series } from "./MinuteColumns";

export const DOMAIN_SERIES: Series[] = [
  { name: "公开片库", color: "var(--c-pub)" },
  { name: "私密空间", color: "var(--c-priv)" },
];

export const dayRows = (days: AdminWatchDay[]): ColumnRow[] =>
  days.map((d) => ({ tick: monthDayText(d.date), title: d.date, values: [d.publicSeconds / 60, d.privateSeconds / 60] }));
