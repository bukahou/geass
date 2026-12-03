"use client";

/**
 * 主导航的条目与「当前在哪一项」—— 左边栏与窄屏顶栏第二行共用这一份。
 *
 * ⭐ 内容分类在前 (首页 / 动画 / 电影 / 剧集 / 音乐); 「我的」只在登录后出现 (见 SideBar)。
 */
import { useSearchParams, usePathname } from "next/navigation";
import type { LucideIcon } from "lucide-react";
import { Film, Home, MonitorPlay, Music, Tv } from "lucide-react";
import type { MediaType } from "@/api/v2/generated/model";
import { videoDomain } from "@/components/browse/domains";

const VIDEO_TYPES: MediaType[] = videoDomain.types.map((x) => x.mediaType);
const VIDEO_ICONS: Partial<Record<MediaType, LucideIcon>> = { anime: Tv, movie: Film, drama: MonitorPlay };

export interface NavItem {
  key: string;
  href: string;
  icon: LucideIcon;
  /** 有就是某一类作品 (取类型名与数量); 没有就按 key 取文案 */
  mediaType?: MediaType;
}

export const CONTENT_NAV: NavItem[] = [
  { key: "home", href: "/", icon: Home },
  ...VIDEO_TYPES.map((mt) => ({ key: mt, href: `/video?type=${mt}`, icon: VIDEO_ICONS[mt] ?? Tv, mediaType: mt })),
  { key: "music", href: "/music", icon: Music, mediaType: "album" as MediaType },
];

/** 当前在哪一项: 首页、某一类 (/video?type=x、/video/x/123、/video/by?type=x 都算 x)、音乐、私密、「我的」某页 (me:history) */
export function useCurrentNav(): string {
  const pathname = usePathname();
  const type = useSearchParams().get("type");
  if (pathname === "/") return "home";
  if (pathname.startsWith("/music")) return "music";
  if (pathname.startsWith("/private")) return "private";
  if (pathname.startsWith("/me/")) return `me:${pathname.split("/")[2]}`;
  if (pathname.startsWith("/video")) {
    const fromPath = pathname.split("/")[2];
    return (VIDEO_TYPES as string[]).includes(fromPath) ? fromPath : (type ?? "");
  }
  return "";
}
