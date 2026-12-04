"use client";

/**
 * 「我的私密」(/private/me/*) —— 私密作品的历史 / 收藏 / 在追 (「我的」只放公开, 私密的在私密区里)。
 *
 * ⭐ 矮头部: 小标签「我的私密」+ 页名 + 数量, 底图取这一页最靠前的那部作品; 三个页签在头部里 (分区导航在左边栏)。
 * ⭐ 数量、一句说明、底图由各页声明 (components/me/meHero.ts), 头部挂在布局里, 切页签不重建。
 * ⭐ 挂在 /private 下: 权限判断与隐私遮罩由私密区外层统一套上 (private/layout.tsx), 头部在遮罩里 (它有作品的图)。
 */
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { useMeHeroStore } from "@/components/me/meHero";
import { MeHead } from "@/components/private/me/MeHead";
import { PRIVATE_ME } from "@/components/private/shell/privateNav";
import b from "@/components/browse/Browse.module.css";
import { useCrumbs } from "@/components/shell/chrome";

export default function Layout({ children }: { children: ReactNode }) {
  const t = useTranslations("me");
  const tp = useTranslations("private");
  const pathname = usePathname();
  const info = useMeHeroStore((st) => st.info);
  const current = PRIVATE_ME.find((x) => pathname.startsWith(x.href)) ?? PRIVATE_ME[0];
  useCrumbs([{ label: tp("title"), href: "/private" }, { label: tp("mine"), href: "/private/me" }, { label: t(`links.${current.key}`) }]);
  return (
    <>
      <MeHead current={current.key} info={info} />
      <div className={b.wide}>{children}</div>
    </>
  );
}
