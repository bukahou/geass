/** 第一次取数时的占位: 与总览 / 观看两页同一个网格 */
import { BlockSkeleton } from "@/components/desk";
import grid from "./PageGrid.module.css";
import s from "./PageSkeleton.module.css";

export function PageSkeleton() {
  return (
    <div className={grid.grid} aria-busy="true">
      {([["c8", 460], ["c4", 460], ["c5", 420], ["c7", 420]] as const).map(([span, height]) => (
        <div key={span} className={grid[span]}>
          <BlockSkeleton height={height} className={s.block} />
        </div>
      ))}
    </div>
  );
}
