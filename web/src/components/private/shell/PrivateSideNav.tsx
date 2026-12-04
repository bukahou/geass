"use client";

/**
 * 私密空间里的左边栏 (≥821 宽) —— 整个换成私密的导航:
 *   站名 (回私密首页) →「‹ 回公开片库」→ 私密首页 / 各类 (带数量) →「我的私密」三项 (在追带「新 N」)
 *   → 最下面「遮住内容」+ 外观 + 账号。821–1280 宽收成图标栏 (样式沿用公开的左边栏)。
 * ⭐ 只对有私密权限的人出现 (外壳判断); 遮罩不遮它 —— 只有分区名和数量, 遮着也能换分区。
 */
import Link from "next/link";
import { ChevronLeft, EyeOff, Home } from "lucide-react";
import { useTranslations } from "next-intl";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { SideBottom } from "@/components/shell/SideBar";
import { useLibraryCounts, useUpdatesCount } from "@/components/shell/useLibraryCounts";
import side from "@/components/shell/SideBar.module.css";
import { useVeil } from "../veil";
import { PRIVATE_ME, PRIVATE_TYPES, PRIVATE_TYPE_NAV, usePrivateCurrent } from "./privateNav";
import s from "./PrivateShell.module.css";

export function PrivateSideNav() {
  const t = useTranslations("private");
  const me = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const current = usePrivateCurrent();
  const counts = useLibraryCounts();
  const updates = useUpdatesCount(PRIVATE_TYPES);
  const cover = useVeil((st) => st.cover);
  const page = (key: string) => (current === key ? "page" : undefined);
  return (
    <aside className={side.side} aria-label={t("title")}>
      <Link href="/private" className={side.logo} aria-label={t("homeLabel")}>
        <span>geass</span>
        <i aria-hidden />
      </Link>
      <Link href="/" className={s.back} title={t("backPublic")}>
        <ChevronLeft aria-hidden />
        <span>{t("backPublic")}</span>
      </Link>
      <nav className={side.nav} aria-label={t("title")}>
        <Link href="/private" title={t("homeNav")} aria-current={page("home")}>
          <Home aria-hidden />
          <span>{t("homeNav")}</span>
        </Link>
        {PRIVATE_TYPE_NAV.map((it) => {
          const n = counts?.get(it.mediaType);
          const Icon = it.icon;
          return (
            <Link key={it.mediaType} href={it.href} title={typeLabel(it.mediaType)} aria-current={page(it.mediaType)}>
              <Icon aria-hidden />
              <span>{typeLabel(it.mediaType)}</span>
              {n !== undefined && <small>{n}</small>}
            </Link>
          );
        })}
      </nav>
      <div className={side.label}>{t("mine")}</div>
      <nav className={side.nav} aria-label={t("mine")}>
        {PRIVATE_ME.map((it) => {
          const Icon = it.icon;
          return (
            <Link key={it.key} href={it.href} title={me(`links.${it.key}`)} aria-current={page(`me:${it.key}`)}>
              <Icon aria-hidden />
              <span>{me(`links.${it.key}`)}</span>
              {it.key === "follows" && !!updates && <em>{t("newN", { n: updates })}</em>}
            </Link>
          );
        })}
      </nav>
      <SideBottom
        before={
          <button type="button" className={cn(s.hide)} onClick={cover} title={t("veil.cover")}>
            <EyeOff aria-hidden />
            <span>{t("veil.cover")}</span>
          </button>
        }
      />
    </aside>
  );
}
