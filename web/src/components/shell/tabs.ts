/**
 * 五个 tab —— 按【用户意图】划分, ⛔ 不按媒体类型。真理源: iOS `DeskRootView`。
 *
 * ⭐ 每个 tab 必须先回答"它答什么问题", 答不出来就不该是一个 tab:
 *   首页 → 接下来看什么   片库 → 我有什么   音乐 → 听
 *   日记 → 我看过什么     我   → 我留了什么 / 设置
 */
import { BookOpen, Clapperboard, House, Music2, UserRound, type LucideIcon } from "lucide-react";

export interface TabDef {
  key: "home" | "library" | "music" | "diary" | "me";
  href: string;
  icon: LucideIcon;
}

export const TABS: TabDef[] = [
  { key: "home", href: "/", icon: House },
  { key: "library", href: "/library", icon: Clapperboard },
  { key: "music", href: "/music", icon: Music2 },
  { key: "diary", href: "/diary", icon: BookOpen },
  { key: "me", href: "/me", icon: UserRound },
];

/** 当前路径属于哪个 tab —— 作品页等二级页面归到打开它的那一类不可知, 统一不高亮 */
export function activeTab(pathname: string): TabDef["key"] | null {
  if (pathname === "/") return "home";
  const hit = TABS.find((t) => t.href !== "/" && (pathname === t.href || pathname.startsWith(`${t.href}/`)));
  return hit?.key ?? null;
}
