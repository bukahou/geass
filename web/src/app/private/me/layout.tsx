"use client";

/**
 * 「我的私密」(/private/me/*) —— 私密作品的历史 / 收藏 / 在追 (「我的」只放公开, 私密的在私密区里)。
 *
 * ⭐ 头部与私密区其它页同一套 (矮的深色头部 + 私密区的页签 usePrivateTabs, 强调色紫); 下面再一排「历史 / 收藏 / 在追」切换。
 * ⭐ 这个头部有底图 (私密作品), 所以在隐私遮罩里面; 私密区其它页的头部 (PrivateHero) 没有底图, 放在遮罩外面。
 * ⭐ 挂在 /private 下: 权限判断与隐私遮罩由私密区外层统一套上 (private/layout.tsx), 这里不再写一遍。
 * ⭐ 与「我的」同一套组件, 只差 domain=private; 数量与底图同样由各页声明 (components/me/meHero.ts)。
 */
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { Seg } from "@/components/desk";
import { useMeHeroStore } from "@/components/me/meHero";
import { usePrivateTabs } from "@/components/private/PrivateHero";
import { PageHero } from "@/components/shell/PageHero";
import { useCrumbs } from "@/components/shell/chrome";
import s from "@/components/me/Me.module.css";

const TABS = [
  { key: "history", href: "/private/me/history" },
  { key: "favorites", href: "/private/me/favorites" },
  { key: "follows", href: "/private/me/follows" },
] as const;

export default function Layout({ children }: { children: ReactNode }) {
  const t = useTranslations("me");
  const tp = useTranslations("private");
  const pathname = usePathname();
  const info = useMeHeroStore((st) => st.info);
  const current = TABS.find((x) => pathname.startsWith(x.href));
  useCrumbs([{ label: tp("title"), href: "/private" }, { label: t("privateMine"), href: current ? "/private/me" : undefined }, ...(current ? [{ label: t(`links.${current.key}`) }] : [])]);
  const roomTabs = usePrivateTabs();
  return (
    <>
      <PageHero small eyebrow={tp("title")} title={t("privateMine")} count={info.count} sub={info.sub ?? t("privateMineSub")} feature={info.feature} tabs={roomTabs} tab="me" />
      <div className={s.wrap}>
        <div className={s.body}>
          <Seg label={t("privateMine")} value={current?.key ?? null} items={TABS.map((x) => ({ key: x.key, label: t(`links.${x.key}`), href: x.href }))} />
        </div>
        {children}
      </div>
    </>
  );
}
