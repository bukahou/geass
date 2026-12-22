/**
 * 后台的导航条目 —— 左边栏与窄屏共用这一份。只列已经有的页面。
 * ⭐ 窄屏底栏放不下的 (onPhone = "more") 在「更多」页里。
 */
import type { LucideIcon } from "lucide-react";
import { ChartNoAxesColumn, Film, Gauge, LayoutDashboard, Tag } from "lucide-react";
import type { AdminShell } from "@/api/v2/generated/model";
import { QUALITY_PATH, WORKS_PATH } from "../adminPath";

export interface AdminNavItem {
  href: string;
  label: string;
  icon: LucideIcon;
  onPhone: "bar" | "more";
  /** 名字后面带的数 (外壳接口里的哪一个) */
  count?: keyof Pick<AdminShell, "worksTotal" | "qualityPending">;
}

export const ADMIN_NAV: AdminNavItem[] = [
  { href: "/admin", label: "总览", icon: LayoutDashboard, onPhone: "bar" },
  { href: WORKS_PATH, label: "作品", icon: Film, onPhone: "bar", count: "worksTotal" },
  { href: QUALITY_PATH, label: "画质", icon: Gauge, onPhone: "bar", count: "qualityPending" },
  { href: "/admin/watch", label: "观看", icon: ChartNoAxesColumn, onPhone: "bar" },
  { href: "/admin/tags", label: "标签", icon: Tag, onPhone: "more" },
];

export const MORE_NAV = ADMIN_NAV.filter((it) => it.onPhone === "more");
