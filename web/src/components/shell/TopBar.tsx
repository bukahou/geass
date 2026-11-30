"use client";

/**
 * 顶栏: 站名 · 按内容分的导航 (动漫 / 电影 / 剧集 / 音乐, 带数量) · 搜索 · 明暗 · 登录或头像。
 *
 * ⭐ 访客状态就是正稿: 导航只有内容, 没有个人入口; 登录后「登录」换成头像 (个人的东西都在头像菜单里)。
 * ⭐ 私密入口只对有 content:adult 的人显示 —— 入口本身也是信息 ("这里有私密内容")。
 * ⭐ 首页顶部透明, 压在主打位的封面氛围光上; 往下滚或在别的页面是磨砂实底。
 * ⚠️ 读了 useSearchParams (当前在哪一类), 外壳里用 <Suspense> 包着它。
 */
import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { Contrast, Moon, Search, Sun } from "lucide-react";
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { buttonClass, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useAuthStore } from "@/store/authStore";
import { AccountMenu } from "./AccountMenu";
import { PERM_ADULT, loginHref } from "./routes";
import { videoDomain } from "@/components/browse/domains";
import { useSearchUi } from "./searchUi";
import { useTheme } from "./theme";
import { useLibraryCounts } from "./useLibraryCounts";
import { usePermissions } from "./usePermissions";
import s from "./TopBar.module.css";

const VIDEO_TYPES: MediaType[] = videoDomain.types.map((x) => x.mediaType);

/** 当前在哪一项 —— /video?type=x、/video/x/123、/video/by?type=x 都算 x */
function currentNav(pathname: string, type: string | null): string {
  if (pathname.startsWith("/music")) return "music";
  if (pathname.startsWith("/private")) return "private";
  if (pathname.startsWith("/video")) {
    const fromPath = pathname.split("/")[2];
    return (VIDEO_TYPES as string[]).includes(fromPath) ? fromPath : (type ?? "");
  }
  return "";
}

export function TopBar() {
  const t = useTranslations("nav");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  const type = useSearchParams().get("type");
  const counts = useLibraryCounts();
  const can = usePermissions();
  const authed = useAuthStore((st) => st.isAuthenticated);
  const openSearch = useSearchUi((st) => st.setOpen);
  const { choice, cycle } = useTheme();
  const current = currentNav(pathname, type);
  const home = pathname === "/";

  // 首页顶部透明 (压在主打位上), 滚过一点就换成实底
  const [scrolled, setScrolled] = useState(false);
  useEffect(() => {
    const on = () => setScrolled(window.scrollY > 24);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);

  const items: { key: string; href: string; label: string; count?: number; priv?: boolean }[] = [
    ...VIDEO_TYPES.map((mt) => ({ key: mt, href: `/video?type=${mt}`, label: typeLabel(mt), count: counts?.get(mt) })),
    { key: "music", href: "/music", label: t("music"), count: counts?.get("album") },
    ...(can(PERM_ADULT) ? [{ key: "private", href: "/private", label: t("private"), priv: true }] : []),
  ];
  const ThemeIcon = choice === "light" ? Sun : choice === "dark" ? Moon : Contrast;

  return (
    <header className={cn(s.top, (!home || scrolled) && s.solid)}>
      <div className={s.inner}>
        <Link href="/" className={s.logo} aria-label={t("home")}>
          geass<i aria-hidden />
        </Link>
        <nav className={s.nav} aria-label={t("label")}>
          {items.map((it) => (
            <Link key={it.key} href={it.href} className={it.priv ? s.priv : undefined} aria-current={it.key === current ? "page" : undefined}>
              {it.label}
              {it.count !== undefined && <small>{it.count}</small>}
            </Link>
          ))}
        </nav>
        <div className={s.right}>
          <button type="button" className={s.search} onClick={() => openSearch(true)} title={t("searchHint")}>
            <Search aria-hidden />
            <span>{t("searchPlaceholder")}</span>
            <kbd>/</kbd>
          </button>
          <button type="button" className={s.icon} onClick={cycle} title={t(`theme.${choice}`)} aria-label={t(`theme.${choice}`)}>
            <ThemeIcon />
          </button>
          {authed ? (
            <AccountMenu />
          ) : (
            <Link href={loginHref(pathname)} className={buttonClass({ variant: "pri", size: "sm" })}>
              {t("login")}
            </Link>
          )}
        </div>
      </div>
    </header>
  );
}
