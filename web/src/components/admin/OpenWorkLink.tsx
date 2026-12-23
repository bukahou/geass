"use client";

/**
 * 打开一部作品、或一个人的侧板: 留在当前页, 地址里加 ?open=类型:编号 / ?open=user:编号。
 * ⭐ data-work 是关上侧板后焦点回来的记号 (见 sheet/SheetFrame)。
 */
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type { MouseEvent, ReactNode } from "react";
import type { MediaType } from "@/api/v2/generated/model";
import { openHref, userKey, workKey } from "./adminPath";

export function useOpenHref(): (mediaType: MediaType, mediaId: number) => string {
  const pathname = usePathname();
  const params = useSearchParams();
  return (mediaType, mediaId) => openHref(pathname, new URLSearchParams(params), workKey(mediaType, mediaId));
}

export function OpenWorkLink({ mediaType, mediaId, title, children }: { mediaType: MediaType; mediaId: number; title?: string; children: ReactNode }) {
  const href = useOpenHref()(mediaType, mediaId);
  return (
    <Link href={href} scroll={false} title={title} data-work={workKey(mediaType, mediaId)}>
      {children}
    </Link>
  );
}

export function useOpenUserHref(): (userId: string) => string {
  const pathname = usePathname();
  const params = useSearchParams();
  return (userId) => openHref(pathname, new URLSearchParams(params), userKey(userId));
}

/** 凡是写着人名的地方都用它; 账号已经不在了 (没有 userId) 时只是文字 */
export function OpenUserLink({ userId, children }: { userId?: string; children: ReactNode }) {
  const open = useOpenUserHref();
  if (!userId) return <span>{children}</span>;
  return (
    <Link href={open(userId)} scroll={false} data-work={userKey(userId)}>
      {children}
    </Link>
  );
}

/** 整行可点: 点在链接、按钮上按它们自己的来; 正在选字时不跳。键盘用行里的那个链接。 */
export function useRowLink(): (href: string, options?: { scroll?: boolean }) => (e: MouseEvent) => void {
  const router = useRouter();
  return (href, options) => (e) => {
    if ((e.target as HTMLElement).closest("a, button, input, select, label")) return;
    if (window.getSelection()?.toString()) return;
    router.push(href, options);
  };
}
