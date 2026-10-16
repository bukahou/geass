"use client";

/**
 * 一行导航: 左 领域页签 (视频 / 音乐 / 私密) · 中 搜索框 · 右 历史 / 收藏 / 在追 / 片单 + 头像。
 *
 * ⭐ 横幅里与紧凑顶栏里各放一份, 内容相同、配色不同 (variant)。
 * ⭐ 左右两组【贴视口两边】, 不受内容区宽度限制 (2026-10-10 用户: 参考 B 站, "显示都在顶部两边")。
 * ⭐ 「在追」图标【不显示数字】(用户裁定)。
 * ⚠️ 横幅上的字是纯白 + 阴影 + 横幅顶部暗色渐变 —— 背后是一面花哨的海报墙, 不这样就看不清 (用户反馈过)。
 */
import { GeassMark } from "@/components/brand/GeassMark";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { History, ListVideo, LogIn, Search, Star, Tv } from "lucide-react";
import { cn } from "@/components/desk/cn";
import { SECTIONS, loginHref, meEntryHref, searchPathFor } from "./routes";
import { useAuthStore } from "@/store/authStore";
import { AccountMenu } from "./AccountMenu";
import { usePermissions } from "./usePermissions";

// 地址按当前区域算 (私密区里指向「我的私密」), 见 meEntryHref
const ENTRIES = [
  { key: "history", icon: History },
  { key: "favorites", icon: Star },
  { key: "follows", icon: Tv },
  { key: "collections", icon: ListVideo },
] as const;

export function NavRow({ pathname, variant }: { pathname: string; variant: "banner" | "bar" }) {
  const t = useTranslations("nav");
  const me = useTranslations("me");
  const router = useRouter();
  const can = usePermissions();
  const authed = useAuthStore((s) => s.isAuthenticated);
  const sections = SECTIONS.filter((s) => !s.requires || can(s.requires));
  const onBanner = variant === "banner";

  return (
    <div className={cn("nav-row", onBanner ? "on-banner" : "on-bar")}>
      <div className="nav-left">
        {!onBanner && (
          <Link href="/" className="brand">
            <GeassMark />
            <span>Geass</span>
          </Link>
        )}
        <nav aria-label={t("label")} className="nav-domains">
          {sections.map(({ key, href, icon: Icon, owns }) => (
            <Link key={key} href={href} aria-current={owns(pathname) ? "page" : undefined} className={cn(key === "private" && "restricted")}>
              <Icon className="size-[18px]" strokeWidth={1.8} />
              <span>{t(key)}</span>
            </Link>
          ))}
        </nav>
      </div>
      <form
        role="search"
        className="nav-search"
        onSubmit={(e) => {
          e.preventDefault();
          const q = new FormData(e.currentTarget).get("q")?.toString().trim() ?? "";
          const path = searchPathFor(pathname);
          router.push(q ? `${path}?q=${encodeURIComponent(q)}` : path);
        }}
      >
        <input name="q" type="search" data-global-search={variant} placeholder={t(pathname.startsWith("/private") ? "searchPlaceholderPrivate" : "searchPlaceholder")} aria-label={t("search")} />
        <kbd>/</kbd>
        <button type="submit" aria-label={t("search")}>
          <Search className="size-[17px]" />
        </button>
      </form>
      <div className="nav-right">
        {!authed ? (
          // ⭐ 访客: 个人入口点了也只会去登录 —— 不如直接给一个「登录」, 登录完回到当前页
          <Link href={loginHref(pathname)} className="nav-ent">
            <LogIn className="size-5" strokeWidth={1.8} />
            <span>{t("login")}</span>
          </Link>
        ) : (
          <>
        {ENTRIES.map(({ key, icon: Icon }) => {
          const href = meEntryHref(key, pathname);
          return (
          <Link key={key} href={href} className="nav-ent" aria-current={pathname.startsWith(href) ? "page" : undefined}>
            <Icon className="size-5" strokeWidth={1.8} />
            <span>{me(`links.${key}`)}</span>
          </Link>
          );
        })}
        <AccountMenu />
          </>
        )}
      </div>
    </div>
  );
}
