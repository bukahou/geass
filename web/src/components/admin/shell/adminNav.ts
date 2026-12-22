/** 后台的导航条目 —— 左边栏与窄屏底栏共用这一份。只列已经有的页面。 */
import type { LucideIcon } from "lucide-react";
import { ChartNoAxesColumn, LayoutDashboard } from "lucide-react";

export const ADMIN_NAV: { href: string; label: string; icon: LucideIcon }[] = [
  { href: "/admin", label: "总览", icon: LayoutDashboard },
  { href: "/admin/watch", label: "观看", icon: ChartNoAxesColumn },
];
