/**
 * 小徽标。
 *   ac     强调色实底 —— ⭐ 只给"还在进行"的事 (新集 / 续播 / 今日)
 *   ink    压在封面上的深色半透明 (评分 / 在追)
 *   soft   强调色淡底 (这台设备 / 私密空间)
 *   line   描边 (自动片单 / 类型)
 *   ok / danger  账号状态 (语义色, 与强调色分开)
 */
import type { ReactNode } from "react";
import { cn } from "./cn";
import s from "./Badge.module.css";

export type BadgeTone = "ac" | "ink" | "soft" | "line" | "ok" | "danger";

export function Badge({ tone = "line", className, children }: { tone?: BadgeTone; className?: string; children: ReactNode }) {
  return <span className={cn(s.badge, s[tone], className)}>{children}</span>;
}
