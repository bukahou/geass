"use client";

/**
 * 打开一部作品的侧板: 留在当前页, 地址里加 ?open=类型:编号。
 * ⭐ data-work 是关上侧板后焦点回来的记号 (见 sheet/SheetFrame)。
 */
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type { MouseEvent, ReactNode } from "react";
import type { MediaType } from "@/api/v2/generated/model";
import { openHref, workKey } from "./adminPath";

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

/** 整行可点: 点在链接、按钮上按它们自己的来; 正在选字时不跳。键盘用行里的那个链接。 */
export function useRowLink(): (href: string, options?: { scroll?: boolean }) => (e: MouseEvent) => void {
  const router = useRouter();
  return (href, options) => (e) => {
    if ((e.target as HTMLElement).closest("a, button, input, select, label")) return;
    if (window.getSelection()?.toString()) return;
    router.push(href, options);
  };
}
