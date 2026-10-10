"use client";

/**
 * 「我的」外框 (B7, 按设计稿): 宽屏左侧栏, 窄屏顶部页签。
 *
 *   ┌──────────┐ ┌─────────────────────────────┐
 *   │ (武) 名字 │ │ 页面内容                     │
 *   │ @username│ │                             │
 *   │ 个人信息  │ │                             │
 *   │▌观看历史  │ │                             │
 *   │ 收藏 …   │ │                             │
 *   └──────────┘ └─────────────────────────────┘
 *
 * ⭐ 当前页: 琥珀左边线 + 底色。片单详情 (/me/collections/{id}) 也算在「片单」下。
 */
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { cn } from "@/components/desk/cn";
import { useAuthStore } from "@/store/authStore";
import { useMeLinks } from "./useMeLinks";

export function MeLayout({ children }: { children: ReactNode }) {
  const t = useTranslations("me");
  const pathname = usePathname();
  const user = useAuthStore((s) => s.user);
  const links = useMeLinks();
  const name = user?.name || user?.username || "";
  const isCurrent = (href: string) => (href === "/me" ? pathname === "/me" : pathname === href || pathname.startsWith(`${href}/`));

  return (
    <div className="mx-auto flex w-full max-w-[1600px] items-start gap-8 px-4 py-6 min-[900px]:px-8">
      <nav aria-label={t("mine")} className="sticky top-20 hidden w-[200px] shrink-0 flex-col gap-0.5 min-[900px]:flex">
        <div className="flex items-center gap-2.5 px-3 pb-4 pt-1.5">
          <span className="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-full bg-sunken text-row-title font-semibold text-ink">
            {user?.avatarUrl ? <img src={user.avatarUrl} alt="" className="size-full object-cover" /> : name.slice(0, 1).toUpperCase()}
          </span>
          <span className="flex min-w-0 flex-col">
            <b className="truncate text-row-title text-ink">{name}</b>
            <small className="truncate font-mono text-numeric text-faint">@{user?.username}</small>
          </span>
        </div>
        {links.map((l) => (
          <Link
            key={l.key}
            href={l.href}
            aria-current={isCurrent(l.href) ? "page" : undefined}
            className={cn(
              "rounded-[10px] border-l-2 px-3 py-2 text-row-title",
              isCurrent(l.href) ? "border-accent bg-sunken font-semibold text-ink" : "border-transparent text-muted hover:bg-sunken hover:text-ink",
            )}
          >
            {t(`links.${l.key}`)}
          </Link>
        ))}
      </nav>
      <div className="me-main flex min-w-0 flex-1 flex-col gap-4">
        <nav aria-label={t("mine")} className="-mx-4 flex gap-1 overflow-x-auto px-4 pb-1 min-[900px]:hidden">
          {links.map((l) => (
            <Link
              key={l.key}
              href={l.href}
              aria-current={isCurrent(l.href) ? "page" : undefined}
              className={cn(
                "shrink-0 rounded-full px-3.5 py-1.5 text-caption",
                isCurrent(l.href) ? "bg-cta-fill font-semibold text-cta-ink" : "bg-sunken text-muted",
              )}
            >
              {t(`links.${l.key}`)}
            </Link>
          ))}
        </nav>
        {children}
      </div>
    </div>
  );
}
