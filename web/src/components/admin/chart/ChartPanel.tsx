"use client";

/** 带「看图 / 看表格」切换的一块图。表格是同一份数据的全部数字, 新的在前。单位在这里定一次, 副标题、图、表格都用它。 */
import { useState, type ReactNode } from "react";
import { ChartNoAxesColumn, Table2 } from "lucide-react";
import { Panel } from "../Panel";
import table from "../Table.module.css";
import type { ColumnRow } from "./columnLayout";
import { DurationColumns, type Series } from "./DurationColumns";
import { durationUnit } from "./durationUnit";
import s from "./Chart.module.css";

interface Props {
  title: string;
  /** 副标题里单位前面的那半句 */
  sub?: string;
  className?: string;
  /** 图上方的内容 (总览的几个大数) */
  children?: ReactNode;
  rows: ColumnRow[];
  series: Series[];
  height: number;
  tickEvery?: number;
  /** 表格第一列的名字 */
  rowName: string;
}

export function ChartPanel({ title, sub, className, children, rows, series, height, tickEvery, rowName }: Props) {
  const [asTable, setAsTable] = useState(false);
  const unit = durationUnit(rows);
  const action = asTable ? "看图" : "看表格";
  return (
    <Panel
      title={title}
      sub={`${sub ? `${sub}，` : ""}单位${unit.name}`}
      className={className}
      right={
        <button type="button" className={s.swap} onClick={() => setAsTable(!asTable)} aria-pressed={asTable} title={action} aria-label={`${title}：${action}`}>
          {asTable ? <ChartNoAxesColumn aria-hidden /> : <Table2 aria-hidden />}
        </button>
      }
    >
      {children}
      {series.length > 1 && <Legend items={series} />}
      {asTable ? (
        <div className={s.numbers} style={{ height }} tabIndex={0} role="region" aria-label={`${title}的数字`}>
          <table className={table.table}>
            <thead>
              <tr>
                <th>{rowName}</th>
                {series.map((one) => (
                  <th key={one.name} className={table.num}>
                    {one.name}（{unit.name}）
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {[...rows].reverse().map((r) => (
                <tr key={r.title}>
                  <td>{r.title}</td>
                  {r.seconds.map((v, i) => (
                    <td key={series[i].name} className={table.num}>
                      {unit.number(v)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <DurationColumns label={title} rows={rows} series={series} unit={unit} height={height} tickEvery={tickEvery} />
      )}
    </Panel>
  );
}

export function Legend({ items }: { items: { name: string; color: string }[] }) {
  return (
    <div className={s.legend}>
      {items.map((one) => (
        <span key={one.name}>
          <i style={{ background: one.color }} />
          {one.name}
        </span>
      ))}
    </div>
  );
}
