"use client";

/**
 * 「我的」外框: 矮的深色头部 (小标签「我的 · 用户名」、页名 + 数量、一句说明、页签) + 内容。
 *
 * ⭐ 页签与头像菜单同一份清单 (useMeLinks); 当前页签按路径判断 —— 片单详情也算在「片单」下。
 * ⭐ 数量、说明、底图由各页声明 (meHero.ts): 底图取这一页最靠前的那部作品, 没有就是近黑 + 强调色的光。
 * ⭐ 顶栏的「现在在哪」: 我的 / 页名 (片单详情: 我的 / 片单 / 片单名)。
 */
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { PageHero } from "@/components/shell/PageHero";
import { useCrumbs } from "@/components/shell/chrome";
import { ME_LINKS } from "@/components/shell/routes";
import { useMeLinks } from "@/components/shell/useMeLinks";
import { useAuthStore } from "@/store/authStore";
import { useMeHeroStore } from "./meHero";
import s from "./Me.module.css";

export function MeLayout({ children }: { children: ReactNode }) {
  const t = useTranslations("me");
  const pathname = usePathname();
  const user = useAuthStore((st) => st.user);
  const info = useMeHeroStore((st) => st.info);
  const links = useMeLinks();
  const current = ME_LINKS.find((l) => pathname === l.href || pathname.startsWith(`${l.href}/`));
  const page = current ? t(`links.${current.key}`) : "";
  // 整屏的 404 (片单不存在): 不画头部与容器宽度。
  // ⚠️ 内容外面那一层 div 始终在同一个位置: 换掉它会让页面重新挂载、重新取数, 又切回有头部 —— 来回打转
  const hidden = !!info.hidden;
  return (
    <>
      <MeCrumbs page={page} pageHref={current?.href} sub={info.title} missing={hidden} />
      {!hidden && (
        <PageHero
          small
          eyebrow={info.eyebrow ?? `${t("mine")} · ${user?.name || user?.username || ""}`}
          title={info.title ?? page}
          count={info.count}
          sub={info.sub}
          feature={info.feature}
          tabs={links.map((l) => ({ key: l.key, label: t(`links.${l.key}`), href: l.href }))}
          tab={current?.key}
        />
      )}
      <div className={hidden ? undefined : s.wrap}>{children}</div>
    </>
  );
}

/**
 * 顶栏的「现在在哪」。
 * ⚠️ 404 时也挂着、改报「找不到页面」: 若把它卸掉, 它卸载时清空的动作会晚于 404 页面自己的声明, 把那一条盖掉。
 */
function MeCrumbs({ page, pageHref, sub, missing }: { page: string; pageHref?: string; sub?: string; missing: boolean }) {
  const t = useTranslations("me");
  const nf = useTranslations("notFound");
  const mine = { label: t("mine"), href: "/me" };
  useCrumbs(missing ? [{ label: nf("crumb") }] : sub && sub.trim() ? [mine, { label: page, href: pageHref }, { label: sub }] : [mine, { label: page }]);
  return null;
}
