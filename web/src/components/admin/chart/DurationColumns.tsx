"use client";

/**
 * 时长的柱图 (SVG, 按实际宽度画) —— 每天 / 每个时段看了多久。单位由 ChartPanel 定好传进来。
 * ⭐ 鼠标: 整条格子都能悬停; 触屏: 点一下; 键盘: 图是一个焦点, 左右键逐根看, Esc 收起; 读屏念当前那一根。
 * ⭐ 「看表格」由 ChartPanel 切换, 表里有全部数字。
 */
import { useState, type KeyboardEvent, type PointerEvent } from "react";
import { durationText } from "../format";
import { ChartTip, type TipContent } from "./ChartTip";
import { columnAt, layoutColumns, type ColumnRow, type Segment } from "./columnLayout";
import { MINUTES, type DurationUnit } from "./durationUnit";
import { useElementWidth } from "./useElementWidth";
import s from "./Chart.module.css";

export interface Series {
  name: string;
  /** CSS 颜色 (变量) */
  color: string;
}

const RADIUS = 4;

/** 上端圆角、下端平的一段 */
function roundedTop({ x, y, width, height }: Segment): string {
  const r = Math.min(RADIUS, height, width / 2);
  return `M${x},${y + height}V${y + r}Q${x},${y} ${x + r},${y}H${x + width - r}Q${x + width},${y} ${x + width},${y + r}V${y + height}Z`;
}

interface Props {
  label: string;
  rows: ColumnRow[];
  series: Series[];
  unit: DurationUnit;
  height: number;
  tickEvery?: number;
}

export function DurationColumns({ label, rows, series, unit, height, tickEvery }: Props) {
  const [ref, width] = useElementWidth<HTMLDivElement>();
  const [active, setActive] = useState<{ index: number; x: number; y: number } | null>(null);
  const layout = width > 0 ? layoutColumns(rows, width, height, unit, tickEvery) : null;

  const tipOf = (index: number): TipContent => {
    const row = rows[index];
    return {
      title: row.title,
      rows: row.seconds.some((v) => v > 0) ? series.map((one, i) => ({ color: one.color, label: one.name, value: unit.text(row.seconds[i]) })) : [{ label: "没有观看" }],
    };
  };

  function showAtPointer(e: PointerEvent<HTMLDivElement>) {
    if (!layout) return;
    const box = e.currentTarget.getBoundingClientRect();
    setActive({ index: columnAt(layout, e.clientX - box.left), x: e.clientX, y: e.clientY });
  }

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (!layout) return;
    if (e.key === "Escape") return setActive(null);
    const last = rows.length - 1;
    const from = active?.index ?? last + 1;
    const to = { ArrowLeft: from - 1, ArrowRight: active ? from + 1 : last, Home: 0, End: last }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    const index = Math.min(last, Math.max(0, to));
    const box = e.currentTarget.getBoundingClientRect();
    const column = layout.columns[index];
    setActive({ index, x: box.left + column.center, y: box.top + (column.segments.at(-1)?.y ?? layout.bottom) });
  }

  const tip = active && active.index < rows.length ? tipOf(active.index) : null;
  return (
    <div
      ref={ref}
      className={s.chart}
      style={{ height }}
      role="group"
      tabIndex={0}
      aria-label={`${label}，柱图，单位${unit.name}。左右键逐项查看`}
      onPointerMove={showAtPointer}
      onPointerDown={showAtPointer}
      // 手指抬起也算离开: 触屏上留着提示, 点别处 (失去焦点) 再收
      onPointerLeave={(e) => e.pointerType === "mouse" && setActive(null)}
      onKeyDown={onKeyDown}
      onBlur={() => setActive(null)}
    >
      {layout && (
        <svg viewBox={`0 0 ${width} ${height}`} height={height} aria-hidden>
          {layout.gridlines.map((g) => (
            <g key={g.y}>
              <line className={s.grid} x1={layout.left} x2={width} y1={g.y} y2={g.y} />
              {g.label !== null && (
                <text x={layout.left - 8} y={g.y + 4} textAnchor="end">
                  {g.label}
                </text>
              )}
            </g>
          ))}
          {layout.columns.map((c, i) => (
            <g key={rows[i].title}>
              {active?.index === i && <rect className={s.hit} x={c.x} y={layout.top} width={layout.bandWidth} height={layout.bottom - layout.top} rx={4} />}
              {c.segments.map((seg) =>
                seg.top ? (
                  <path key={seg.series} d={roundedTop(seg)} fill={series[seg.series].color} />
                ) : (
                  <rect key={seg.series} x={seg.x} y={seg.y} width={seg.width} height={seg.height} fill={series[seg.series].color} />
                ),
              )}
              {c.tick !== null && (
                <text x={c.center} y={height - 5} textAnchor="middle">
                  {c.tick}
                </text>
              )}
            </g>
          ))}
          {layout.peak && (
            <text className={s.peak} x={layout.peak.x} y={layout.peak.y} textAnchor="middle">
              {/* 用分钟画时最高值写成「8 小时 5 分」更好读; 用小时画时与纵轴同一种写法 */}
              {(unit === MINUTES ? durationText : unit.text)(layout.columns[layout.peak.index].total)}
            </text>
          )}
        </svg>
      )}
      <span className={s.srOnly} aria-live="polite">
        {tip && `${tip.title}：${tip.rows.map((r) => `${r.label}${r.value ? ` ${r.value}` : ""}`).join("，")}`}
      </span>
      {active && tip && <ChartTip x={active.x} y={active.y} content={tip} />}
    </div>
  );
}
