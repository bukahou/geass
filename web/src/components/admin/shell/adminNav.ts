/**
 * 后台的导航条目 —— 左边栏与窄屏共用这一份。
 * ⭐ 窄屏底栏放不下的 (onPhone = "more") 在「更多」页里。
 */
import type { LucideIcon } from "lucide-react";
import { ChartNoAxesColumn, Film, Gauge, LayoutDashboard, ShieldCheck, SlidersHorizontal, Tag, Users } from "lucide-react";
import type { AdminShell } from "@/api/v2/generated/model";
import { LOGINS_PATH, OPS_PATH, QUALITY_PATH, USERS_PATH, WORKS_PATH } from "../adminPath";

export interface AdminNavItem {
  href: string;
  label: string;
  icon: LucideIcon;
  onPhone: "bar" | "more";
  /** 名字后面带的数 (外壳接口里的哪一个) */
  count?: keyof Pick<AdminShell, "worksTotal" | "qualityPending" | "accountsTotal">;
}

const TAGS: AdminNavItem = { href: "/admin/tags", label: "标签", icon: Tag, onPhone: "more" };
const USERS: AdminNavItem = { href: USERS_PATH, label: "用户", icon: Users, onPhone: "more", count: "accountsTotal" };
const LOGINS: AdminNavItem = { href: LOGINS_PATH, label: "登录记录", icon: ShieldCheck, onPhone: "more" };
const OPS: AdminNavItem = { href: OPS_PATH, label: "运维", icon: SlidersHorizontal, onPhone: "more" };

/** 左边栏的两组: 片库在前, 管理在后 (label = 组名) */
export const ADMIN_NAV_GROUPS: { label?: string; items: AdminNavItem[] }[] = [
  {
    items: [
      { href: "/admin", label: "总览", icon: LayoutDashboard, onPhone: "bar" },
      { href: WORKS_PATH, label: "作品", icon: Film, onPhone: "bar", count: "worksTotal" },
      { href: QUALITY_PATH, label: "画质", icon: Gauge, onPhone: "bar", count: "qualityPending" },
      { href: "/admin/watch", label: "观看", icon: ChartNoAxesColumn, onPhone: "bar" },
      TAGS,
    ],
  },
  { label: "管理", items: [USERS, LOGINS, OPS] },
];

export const ADMIN_NAV = ADMIN_NAV_GROUPS.flatMap((g) => g.items);

/** 窄屏「更多」页里的次序 */
export const MORE_NAV = [USERS, TAGS, LOGINS, OPS];
