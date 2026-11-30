"use client";

/**
 * 「我的私密」(/private/me/*) —— 私密作品的历史 / 收藏 / 在追 (用户 2026-10-11 裁定: 「我的」只放公开, 私密的在私密区里)。
 * ⭐ 挂在 /private 下: 权限判断与隐私遮罩由私密区外层统一套上 (private/layout.tsx), 这里不再写一遍。
 * ⭐ 与「我的」同一套组件, 只差 domain=private。
 */
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { Seg } from "@/components/desk";
import { Wrap } from "@/components/shell/PageHeader";

const TABS = [
  { key: "history", href: "/private/me/history" },
  { key: "favorites", href: "/private/me/favorites" },
  { key: "follows", href: "/private/me/follows" },
] as const;

export default function Layout({ children }: { children: ReactNode }) {
  const t = useTranslations("me");
  const pathname = usePathname();
  return (
    <Wrap>
      <div style={{ marginBottom: 20 }}>
        <Seg label={t("privateMine")} value={TABS.find((x) => pathname.startsWith(x.href))?.key ?? null} items={TABS.map((x) => ({ key: x.key, label: t(`links.${x.key}`), href: x.href }))} />
      </div>
      {children}
    </Wrap>
  );
}
