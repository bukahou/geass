"use client";

/**
 * 「我的私密」(/private/me/*) —— 私密作品的历史 / 收藏 / 在追 (用户 2026-10-11 裁定: 「我的」只放公开, 私密的在私密区里)。
 * ⭐ 挂在 /private 下: 权限判断与隐私遮罩由私密区外层统一套上 (private/layout.tsx), 这里不再写一遍。
 * ⭐ 与「我的」同一套组件, 只差 domain=private。
 */
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { cn } from "@/components/desk/cn";

const TABS = [
  { key: "history", href: "/private/me/history" },
  { key: "favorites", href: "/private/me/favorites" },
  { key: "follows", href: "/private/me/follows" },
] as const;

export default function Layout({ children }: { children: ReactNode }) {
  const t = useTranslations("me");
  const pathname = usePathname();
  return (
    <div className="flex flex-col">
      <nav aria-label={t("privateMine")} className="mx-auto flex w-full max-w-[1600px] items-center gap-2 px-4 pt-6 min-[900px]:px-8">
        <span className="eyebrow mr-2">{t("privateMine")}</span>
        {TABS.map((tab) => (
          <Link
            key={tab.key}
            href={tab.href}
            aria-current={pathname === tab.href ? "page" : undefined}
            className={cn("rounded-full px-3.5 py-1.5 text-caption", pathname === tab.href ? "bg-cta-fill font-semibold text-cta-ink" : "bg-sunken text-muted hover:text-ink")}
          >
            {t(`links.${tab.key}`)}
          </Link>
        ))}
      </nav>
      {children}
    </div>
  );
}
