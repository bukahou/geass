"use client";

/**
 * 左边栏 (≥821 宽): 站名 · 内容分类 (带数量) · 登录后的「我的」 · 外观 · 账号。
 *
 * ⭐ 访客状态就是正稿: 访客看到的只有内容分类, 「我的」那一组的位置是一张「登录以后多什么」的小卡。
 * ⭐ 私密入口只对有 content:adult 的人显示 (渲染判断, 门禁在网关)。
 * ⭐ 821–1280 宽收成图标栏 (样式里处理); ≤820 整个不显示, 改由顶栏两行承担。
 * ⚠️ 读了 useSearchParams (当前在哪一类), 外壳里用 <Suspense> 包着它。
 */
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { Bookmark, CalendarDays, Clock, Contrast, Heart, List, Lock, Moon, Sun } from "lucide-react";
import { useTranslations } from "next-intl";
import { buttonClass, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useAuthStore } from "@/store/authStore";
import { videoDomain } from "@/components/browse/domains";
import { Avatar } from "./AccountMenu";
import { CONTENT_NAV, useCurrentNav } from "./nav";
import { ME_LINKS, PERM_ADULT, loginHref } from "./routes";
import { THEME_CHOICES, useTheme, type ThemeChoice } from "./theme";
import { useLibraryCounts, useUpdatesCount } from "./useLibraryCounts";
import { usePermissions } from "./usePermissions";
import s from "./SideBar.module.css";

/** 「我的」那组的图标; 有哪些入口取自 ME_LINKS (路由清单只此一份) */
const MINE_ICON: Record<string, typeof Clock> = { history: Clock, follows: Bookmark, favorites: Heart, collections: List, diary: CalendarDays };
const MINE = ME_LINKS.filter((it) => it.group === "works");
/** 公开的「在追」只数公开类型的新集 (私密的在私密空间里数) */
const PUBLIC_TYPES = videoDomain.types.map((x) => x.mediaType);

const THEME_ICON: Record<ThemeChoice, typeof Sun> = { auto: Contrast, light: Sun, dark: Moon };

export function SideBar() {
  const t = useTranslations("nav");
  const me = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  const current = useCurrentNav();
  const counts = useLibraryCounts();
  const updates = useUpdatesCount(PUBLIC_TYPES);
  const can = usePermissions();
  const authed = useAuthStore((st) => st.isAuthenticated);

  return (
    <aside className={s.side} aria-label={t("label")}>
      <Link href="/" className={s.logo} aria-label={t("home")}>
        <span>geass</span>
        <i aria-hidden />
      </Link>

      <nav className={s.nav} aria-label={t("label")}>
        {CONTENT_NAV.map((it) => {
          const Icon = it.icon;
          const label = it.key === "home" ? t("home") : it.key === "music" ? t("music") : typeLabel(it.mediaType!);
          const n = it.mediaType ? counts?.get(it.mediaType) : undefined;
          return (
            <Link key={it.key} href={it.href} title={label} aria-current={current === it.key ? "page" : undefined}>
              <Icon aria-hidden />
              <span>{label}</span>
              {n !== undefined && <small>{n}</small>}
            </Link>
          );
        })}
      </nav>

      {authed ? (
        <>
          <div className={s.label}>{me("mine")}</div>
          <nav className={s.nav} aria-label={me("mine")}>
            {MINE.map((it) => {
              const Icon = MINE_ICON[it.key] ?? List;
              const label = me(`links.${it.key}`);
              return (
                <Link key={it.key} href={it.href} title={label} aria-current={current === `me:${it.key}` ? "page" : undefined}>
                  <Icon aria-hidden />
                  <span>{label}</span>
                  {it.key === "follows" && !!updates && <em>{t("newN", { n: updates })}</em>}
                </Link>
              );
            })}
            {can(PERM_ADULT) && (
              <Link href="/private" title={t("private")} className={s.priv} aria-current={current === "private" ? "page" : undefined}>
                <Lock aria-hidden />
                <span>{t("private")}</span>
              </Link>
            )}
          </nav>
        </>
      ) : (
        <>
          <div className={s.label}>{t("afterLogin")}</div>
          <div className={s.loginCard}>
            <p>{t("loginPerks")}</p>
            <Link href={loginHref(pathname)} className={buttonClass({ variant: "pri", size: "sm" })}>
              {t("login")}
            </Link>
          </div>
        </>
      )}

      <SideBottom />
    </aside>
  );
}

/** 左边栏最下面: 外观三选一 + 账号 (私密空间的左边栏也用它, 上面再加一个「遮住内容」) */
export function SideBottom({ before }: { before?: ReactNode }) {
  const t = useTranslations("nav");
  const authed = useAuthStore((st) => st.isAuthenticated);
  const user = useAuthStore((st) => st.user);
  const { choice, choose, cycle } = useTheme();
  return (
    <div className={s.bottom}>
      {before}
      {/* ⭐ 点当前那一项 = 换到下一种 —— 图标栏里只露出当前那一个, 靠它循环切换 */}
      <div className={s.theme} role="group" aria-label={t("appearance")}>
        {THEME_CHOICES.map((k) => {
          const Icon = THEME_ICON[k];
          return (
            <button key={k} type="button" className={cn(choice === k && s.on)} onClick={() => (choice === k ? cycle() : choose(k))} title={t(`themeShort.${k}`)} aria-label={t(`themeShort.${k}`)} aria-pressed={choice === k}>
              <Icon aria-hidden />
            </button>
          );
        })}
      </div>
      {authed ? (
        <Link href="/me/profile" className={s.user} title={user?.name || user?.username}>
          <Avatar className={s.avatar} />
          <span>
            <b>{user?.name || user?.username}</b>
            <small>{t("accountSub")}</small>
          </span>
        </Link>
      ) : (
        <div className={s.user}>
          <span className={cn(s.avatar, s.guest)} aria-hidden>
            {[...t("guest")][0]}
          </span>
          <span>
            <b>{t("guest")}</b>
            <small>{t("guestSub")}</small>
          </span>
        </div>
      )}
    </div>
  );
}
