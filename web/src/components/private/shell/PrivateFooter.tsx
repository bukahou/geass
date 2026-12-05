"use client";

/**
 * 私密空间的页脚: 一句话 + 逛 (私密各类带数量) + 我的私密三项与「回公开片库」+ 外观与语言。
 * ⭐ 版式与公开页脚同一套 (shell/Footer.module.css); 类型清单取自私密领域配置。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { useMediaTypeLabel } from "@/components/desk";
import { FooterPrefs } from "@/components/shell/Footer";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import f from "@/components/shell/Footer.module.css";
import { PRIVATE_ME, PRIVATE_TYPE_NAV } from "./privateNav";

export function PrivateFooter() {
  const t = useTranslations("private");
  const nav = useTranslations("nav");
  const me = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  return (
    <footer className={f.foot}>
      <div className={f.inner}>
        <div className={f.about}>
          <Link href="/private" className={f.logo}>
            geass<i aria-hidden />
          </Link>
          <p>{t("footerTagline")}</p>
        </div>
        <nav className={f.links} aria-label={nav("browse")}>
          <h3>{nav("browse")}</h3>
          {PRIVATE_TYPE_NAV.map((it) => {
            const n = counts?.get(it.mediaType);
            return (
              <Link key={it.mediaType} href={it.href}>
                {typeLabel(it.mediaType)}
                {n !== undefined && <small>{n}</small>}
              </Link>
            );
          })}
        </nav>
        <nav className={f.links} aria-label={t("mine")}>
          <h3>{t("mine")}</h3>
          {PRIVATE_ME.map((it) => (
            <Link key={it.key} href={it.href}>
              {me(`links.${it.key}`)}
            </Link>
          ))}
          <Link href="/">{t("backPublic")}</Link>
        </nav>
        <FooterPrefs />
      </div>
      <div className={f.base}>
        <span>{t.rich("footerKeys", { kbd: (c) => <kbd>{c}</kbd> })}</span>
        <span>{t("footerSite")}</span>
      </div>
    </footer>
  );
}
