"use client";

/** 带「看图 / 看表格」切换的一块图。表格是同一份数据的全部数字, 新的在前。 */
import { useState, type ReactNode } from "react";
import { ChartNoAxesColumn, Table2 } from "lucide-react";
import { Panel } from "../Panel";
import table from "../Table.module.css";
import type { ColumnRow } from "./columnLayout";
import { MinuteColumns, type Series } from "./MinuteColumns";
import s from "./Chart.module.css";

interface Props {
  title: string;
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
  const action = asTable ? "看图" : "看表格";
  return (
    <Panel
      title={title}
      sub={sub}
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
                    {one.name}（分钟）
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {[...rows].reverse().map((r) => (
                <tr key={r.title}>
                  <td>{r.title}</td>
                  {r.values.map((v, i) => (
                    <td key={series[i].name} className={table.num}>
                      {Math.round(v).toLocaleString("zh-CN")}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <MinuteColumns label={title} rows={rows} series={series} height={height} tickEvery={tickEvery} />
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
