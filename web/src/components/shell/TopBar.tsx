"use client";

/**
 * 顶栏。
 *
 * ≥821 宽: 左边是「现在在哪」(页面声明, 见 chrome.ts), 右边是搜索与登录 / 头像 —— 分类导航在左边栏。
 * ≤820 宽: 没有左边栏, 顶栏两行: 站名 · 搜索 · 外观 · 登录, 第二行是可横滑的分类。
 *
 * ⭐ 页面顶端透明, 压在每页的深色头部上 (所以透明时字是浅色的, 浅色外观下也一样); 滚过 24px 换成毛玻璃实底。
 * ⭐ 私密入口只对有 content:adult 的人显示 (窄屏第二行)。
 * ⭐ 私密空间里 (有权限时): 站名回私密首页; 窄屏第二行换成「‹ 公开」+ 私密各类, 第一行多一个「遮住」;
 *   搜索框写「在私密空间里搜」(点开的面板默认停在私密域, 见 SearchPalette)。
 * ⚠️ 读了 useSearchParams (当前在哪一类), 外壳里用 <Suspense> 包着它。
 */
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { ChevronLeft, Contrast, EyeOff, Moon, Search, Sun } from "lucide-react";
import { useTranslations } from "next-intl";
import { buttonClass, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { PRIVATE_TYPE_NAV, usePrivateCurrent } from "@/components/private/shell/privateNav";
import ps from "@/components/private/shell/PrivateShell.module.css";
import { useVeil } from "@/components/private/veil";
import { useAuthStore } from "@/store/authStore";
import { AccountMenu } from "./AccountMenu";
import { useChrome } from "./chrome";
import { CONTENT_NAV, useCurrentNav } from "./nav";
import { PERM_ADULT } from "./routes";
import { useSearchUi } from "./searchUi";
import { useTheme } from "./theme";
import { useLibraryCounts } from "./useLibraryCounts";
import { useLoginHref } from "./useLoginHref";
import { usePermissions } from "./usePermissions";
import s from "./TopBar.module.css";

export function TopBar() {
  const t = useTranslations("nav");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  const current = useCurrentNav();
  const counts = useLibraryCounts();
  const can = usePermissions();
  const authed = useAuthStore((st) => st.isAuthenticated);
  const login = useLoginHref();
  const crumbs = useChrome((st) => st.crumbs);
  const openSearch = useSearchUi((st) => st.setOpen);
  const { choice, cycle } = useTheme();
  const privateNow = usePrivateCurrent();
  const coverVeil = useVeil((st) => st.cover);
  const inPrivate = pathname.startsWith("/private") && authed && can(PERM_ADULT);

  const [scrolled, setScrolled] = useState(false);
  useEffect(() => {
    const on = () => setScrolled(window.scrollY > 24);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);

  // 窄屏第二行: 内容分类 (不含首页 —— 站名就是首页) + 有权限时的私密
  const rowTwo = CONTENT_NAV.filter((it) => it.key !== "home");
  const ThemeIcon = choice === "light" ? Sun : choice === "dark" ? Moon : Contrast;

  return (
    <header className={cn(s.top, scrolled && s.solid)}>
      <div className={s.inner}>
        <Link href={inPrivate ? "/private" : "/"} className={s.logo} aria-label={t("home")}>
          geass<i aria-hidden />
        </Link>
        <nav className={s.crumbs} aria-label={t("whereAmI")}>
          {crumbs.map((c, i) =>
            i === crumbs.length - 1 || !c.href ? (
              <b key={i}>{c.label}</b>
            ) : (
              <span key={i}>
                <Link href={c.href}>{c.label}</Link>
                <i aria-hidden>/</i>
              </span>
            ),
          )}
        </nav>
        {inPrivate ? (
          <nav className={s.nav} aria-label={t("label")}>
            <Link href="/" className={ps.pub}>
              <ChevronLeft aria-hidden />
              {t("public")}
            </Link>
            {PRIVATE_TYPE_NAV.map((it) => {
              const n = counts?.get(it.mediaType);
              return (
                <Link key={it.mediaType} href={it.href} aria-current={privateNow === it.mediaType ? "page" : undefined}>
                  {typeLabel(it.mediaType)}
                  {n !== undefined && <small>{n}</small>}
                </Link>
              );
            })}
          </nav>
        ) : (
          <nav className={s.nav} aria-label={t("label")}>
            {rowTwo.map((it) => {
              const label = it.key === "music" ? t("music") : typeLabel(it.mediaType!);
              const n = it.mediaType ? counts?.get(it.mediaType) : undefined;
              return (
                <Link key={it.key} href={it.href} aria-current={current === it.key ? "page" : undefined}>
                  {label}
                  {n !== undefined && <small>{n}</small>}
                </Link>
              );
            })}
            {authed && can(PERM_ADULT) && (
              <Link href="/private" className={s.priv} aria-current={current === "private" ? "page" : undefined}>
                {t("private")}
              </Link>
            )}
          </nav>
        )}
        <div className={s.right}>
          <button type="button" className={s.search} onClick={() => openSearch(true)} title={t("searchHint")}>
            <Search aria-hidden />
            <span>{t(inPrivate ? "searchPrivate" : "searchPlaceholder")}</span>
            <kbd>/</kbd>
          </button>
          {inPrivate && (
            <button type="button" className={s.icon} onClick={coverVeil} title={t("veil")} aria-label={t("veil")}>
              <EyeOff />
            </button>
          )}
          <button type="button" className={s.icon} onClick={cycle} title={t(`theme.${choice}`)} aria-label={t(`theme.${choice}`)}>
            <ThemeIcon />
          </button>
          {authed ? (
            <AccountMenu />
          ) : (
            <Link href={login} className={cn(buttonClass({ variant: "pri", size: "sm" }), s.login)}>
              {t("login")}
            </Link>
          )}
        </div>
      </div>
    </header>
  );
}
