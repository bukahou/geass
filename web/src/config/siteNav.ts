/**
 * 站点导航清单 —— 「当前可见资源」的唯一事实来源。
 *
 * 左侧导航 (SideNav) / 移动抽屉 (TopBar) / 首页横滑架 (app/page.tsx) 三处
 * 都从这一份派生。此前 SideNav 与首页各维护一份手写清单, 电影上线时只改了
 * 导航没改首页, 漂移了 6 周才被发现 —— 单一来源是防止再次发生的结构性手段。
 *
 * 新增媒体资源的接入步骤只有一步: 在这里加一行, 带上 resource 字段。
 */
import type { LucideIcon } from "lucide-react";
import {
  Home, Film, Tv, Music, Video, PlayCircle, Box, Clapperboard,
} from "lucide-react";
import type { mediaResources } from "./mediaResources";

export interface NavEntry {
  href: string;
  icon: LucideIcon;
  labelZh: string;
  labelJa: string;
  /** 需要 role>=2 才显示 (导航与首页架共用同一门禁) */
  adult?: boolean;
  /**
   * 对应的 mediaResources 配置 key。有此字段的条目首页会自动生成「最新 · X」架。
   * 音乐 (album) 不在 mediaResources 体系内, 首页单独处理; 首页自身无资源。
   */
  resource?: keyof typeof mediaResources;
}

export const NAV_ENTRIES: readonly NavEntry[] = [
  { href: "/",          icon: Home,        labelZh: "首页",   labelJa: "ホーム" },
  { href: "/anime",     icon: Film,        labelZh: "动漫",   labelJa: "アニメ",   resource: "anime" },
  { href: "/drama",     icon: Tv,          labelZh: "影视剧", labelJa: "ドラマ",   resource: "drama" },
  { href: "/movie",     icon: Clapperboard, labelZh: "电影",  labelJa: "映画",     resource: "movie" },
  { href: "/music",     icon: Music,       labelZh: "音乐",   labelJa: "音楽" },
  { href: "/av",        icon: Video,       labelZh: "AV",     labelJa: "AV",       adult: true, resource: "av" },
  { href: "/ura-anime", icon: PlayCircle,  labelZh: "里番",   labelJa: "裏アニメ", adult: true, resource: "uraAnime" },
  { href: "/3d",        icon: Box,         labelZh: "3D",     labelJa: "3D",       adult: true, resource: "threed" },
  { href: "/clip",      icon: Clapperboard, labelZh: "短剧",  labelJa: "ショート", adult: true, resource: "clip" },
];

/** 当前角色可见的导航项 (adult 条目按 role>=2 过滤) */
export function visibleNavEntries(hasAdultAccess: boolean): NavEntry[] {
  return NAV_ENTRIES.filter((e) => !e.adult || hasAdultAccess);
}
