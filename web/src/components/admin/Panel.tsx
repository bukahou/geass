/** 后台页面的两件骨架: 页头 (标题 + 一句说明 + 右侧控件) 与面板 */
import type { ReactNode } from "react";
import { cn } from "@/components/desk/cn";
import s from "./Panel.module.css";

export function PageHead({ title, sub, right }: { title: string; sub?: ReactNode; right?: ReactNode }) {
  return (
    <div className={s.head}>
      <h1>{title}</h1>
      {sub && <p>{sub}</p>}
      {right && <div>{right}</div>}
    </div>
  );
}

/** flush: 表格贴着面板左右边 */
export function Panel({ title, sub, right, flush, className, children }: { title?: string; sub?: string; right?: ReactNode; flush?: boolean; className?: string; children: ReactNode }) {
  return (
    <section className={cn(s.panel, flush && s.flush, className)} aria-label={title}>
      {title && (
        <header>
          <h2>{title}</h2>
          {sub && <span>{sub}</span>}
          {right && <div>{right}</div>}
        </header>
      )}
      {children}
    </section>
  );
}
