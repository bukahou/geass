"use client";

/**
 * 私密空间的导航条目与「当前在哪一项」—— 左边栏、窄屏顶栏第二行、页脚共用这一份。
 * ⭐ 类型清单取自私密领域配置 (browse/domains.ts 的 privateDomain), ⛔ 不另列; 这里只补每类的图标。
 */
import { usePathname, useSearchParams } from "next/navigation";
import type { LucideIcon } from "lucide-react";
import { Bookmark, Box, Clock, Film, Heart, Mic, Tv, Video } from "lucide-react";
import type { MediaType } from "@/api/v2/generated/model";
import { privateDomain } from "@/components/browse/domains";

const ICONS: Partial<Record<MediaType, LucideIcon>> = { av: Video, uraanime: Tv, threed: Box, clip: Film, voice: Mic };

export const PRIVATE_TYPES: MediaType[] = privateDomain.types.map((x) => x.mediaType);

export const PRIVATE_TYPE_NAV = PRIVATE_TYPES.map((mt) => ({ mediaType: mt, href: privateDomain.browseHref(mt), icon: ICONS[mt] ?? Film }));

/** 「我的私密」三页 (历史 / 收藏 / 在追) */
export const PRIVATE_ME = [
  { key: "history", href: "/private/me/history", icon: Clock },
  { key: "favorites", href: "/private/me/favorites", icon: Heart },
  { key: "follows", href: "/private/me/follows", icon: Bookmark },
] as const;

/** 当前在哪一项: home / 某一类 (分类页、作品页、维度页都算那一类) / me:history … / "" (搜索) */
export function usePrivateCurrent(): string {
  const pathname = usePathname();
  const type = useSearchParams().get("type");
  const [, , seg, sub] = pathname.split("/");
  if (seg === "me") return `me:${sub ?? "history"}`;
  if (!seg) return type ?? "home";
  if (seg === "by") return type ?? "";
  if (seg === "search") return "";
  return seg;
}
