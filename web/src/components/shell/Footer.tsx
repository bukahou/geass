"use client";

/**
 * 页脚 —— 每页都有一个收尾: 去哪逛 (带数量)、登录以后多什么 (登录后换成「我的」入口)、外观与语言。
 *
 * ⭐ 整屏的页面 (登录、找不到) 由页面声明不要页脚 (见 chrome.ts 的 useBarePage)。
 */
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { Seg, useMediaTypeLabel } from "@/components/desk";
import { useSetLocale } from "@/i18n/LocaleClientProvider";
import { localeNames, locales, type Locale } from "@/i18n/config";
import { useAuthStore } from "@/store/authStore";
import { CONTENT_NAV } from "./nav";
import { ME_LINKS, loginHref } from "./routes";
import { THEME_CHOICES, useTheme } from "./theme";
import { useLibraryCounts } from "./useLibraryCounts";
import s from "./Footer.module.css";

const MINE_LINKS = ME_LINKS.filter((it) => it.group === "works");

export function Footer() {
  const t = useTranslations("nav");
  const me = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  const counts = useLibraryCounts();
  const authed = useAuthStore((st) => st.isAuthenticated);

  return (
    <footer className={s.foot}>
      <div className={s.inner}>
        <div className={s.about}>
          <Link href="/" className={s.logo}>
            geass<i aria-hidden />
          </Link>
          <p>{t("tagline")}</p>
        </div>
        <nav className={s.links} aria-label={t("browse")}>
          <h3>{t("browse")}</h3>
          {CONTENT_NAV.filter((it) => it.key !== "home").map((it) => {
            const n = it.mediaType ? counts?.get(it.mediaType) : undefined;
            return (
              <Link key={it.key} href={it.href}>
                {it.key === "music" ? t("music") : typeLabel(it.mediaType!)}
                {n !== undefined && <small>{n}</small>}
              </Link>
            );
          })}
        </nav>
        {authed ? (
          <nav className={s.links} aria-label={me("mine")}>
            <h3>{me("mine")}</h3>
            {MINE_LINKS.map((it) => (
              <Link key={it.key} href={it.href}>
                {me(`links.${it.key}`)}
              </Link>
            ))}
          </nav>
        ) : (
          <div className={s.links}>
            <h3>{t("afterLogin")}</h3>
            <span>{t("perkResume")}</span>
            <span>{t("perkFollow")}</span>
            <span>{t("perkCollect")}</span>
            <Link href={loginHref(pathname)} className={s.go}>
              {t("login")}
            </Link>
          </div>
        )}
        <FooterPrefs />
      </div>
      <div className={s.base}>
        <span>{t.rich("keys", { kbd: (c) => <kbd>{c}</kbd> })}</span>
        <span>{t("siteName")}</span>
      </div>
    </footer>
  );
}

/** 外观与语言 (私密空间的页脚也用它) */
export function FooterPrefs() {
  const t = useTranslations("nav");
  const me = useTranslations("me");
  const { choice, choose } = useTheme();
  const locale = useLocale() as Locale;
  const setLocale = useSetLocale();
  return (
    <div className={s.prefs}>
      <h3>{t("display")}</h3>
      <div>
        <span>{t("appearance")}</span>
        <Seg value={choice} label={t("appearance")} items={THEME_CHOICES.map((k) => ({ key: k, label: t(`themeShort.${k}`), onClick: () => choose(k) }))} />
      </div>
      <div>
        <span>{me("language")}</span>
        <Seg value={locale} label={me("language")} items={locales.map((l) => ({ key: l, label: localeNames[l], onClick: () => setLocale(l) }))} />
      </div>
    </div>
  );
}
