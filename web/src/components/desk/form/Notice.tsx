/**
 * 表单里的提示条: 说的是整张表单的事, 不属于某一格。
 *   danger 没成的原因 —— 出现时读屏马上读出来
 *   warn   成了, 但有一件事要留意
 */
import type { ReactNode } from "react";
import { cn } from "@/components/desk/cn";
import s from "./Form.module.css";

export function Notice({ tone = "danger", title, children }: { tone?: "danger" | "warn"; title: string; children?: ReactNode }) {
  return (
    <div className={cn(s.notice, tone === "warn" && s.warn)} role={tone === "danger" ? "alert" : undefined}>
      <b>{title}</b>
      {children && <span>{children}</span>}
    </div>
  );
}
