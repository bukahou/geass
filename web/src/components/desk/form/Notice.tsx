/**
 * 表单里的提示条: 说的是整张表单的事, 不属于某一格。
 *   danger 没成的原因 —— 出现时读屏马上读出来
 *   warn   成了, 但有一件事要留意
 *   ok     成了, 说一声接下来做什么
 */
import type { ReactNode } from "react";
import { cn } from "@/components/desk/cn";
import s from "./Form.module.css";

export function Notice({ tone = "danger", title, children }: { tone?: "danger" | "warn" | "ok"; title: string; children?: ReactNode }) {
  return (
    <div className={cn(s.notice, tone === "warn" && s.warn, tone === "ok" && s.ok)} role={tone === "danger" ? "alert" : undefined}>
      <b>{title}</b>
      {children && <span>{children}</span>}
    </div>
  );
}
