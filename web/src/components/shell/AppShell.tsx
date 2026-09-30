"use client";

/**
 * 全站外壳: 导航 + 登录门。真理源: iOS `DeskRootView` / `DeskNavigation`。
 *
 * # 导航的两种形态
 *   < 600px   底栏 (手机, 拇指够得着) —— 与 iOS 一致
 *   ≥ 600px   顶栏 (吸顶, 高 56px)
 * ⚠️ 宽屏【不用】iOS 的 76px 图标竖栏 (2026-09-30 用户看过后指出不像网页):
 *   那是平板 App 的导航; 网页上"顶栏 + 整页滚动"才是用户熟悉的形态。
 * ⭐ 选中项用琥珀标出 —— iOS 同款。
 *
 * # 登录门
 * v2 整棵子树都要求登录 (网关 RESTPublic* 里没有 /api/v2), 所以【整站】都在登录之后。
 * 只有登录页与第三方登录回调页在门外, 且它们不带导航。
 * ⚠️ 这是【渲染上的】门, 不是安全边界 —— 真正的门禁在网关, 绕过它拿不到任何数据。
 */
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";
import { cn } from "@/components/desk/cn";
import { TABS, activeTab } from "./tabs";

/** 门外的路径 —— 未登录也能看, 且不带导航 */
const PUBLIC_PATHS = ["/login", "/auth/callback"];

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const hydrated = useAuthHydrated();
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const isPublic = PUBLIC_PATHS.some((p) => pathname === p || pathname.startsWith(`${p}/`));

  useEffect(() => {
    if (!hydrated || isPublic || isAuthenticated) return;
    // ⭐ 带上原路径, 登录后回到这里而不是首页
    router.replace(`/login?next=${encodeURIComponent(pathname)}`);
  }, [hydrated, isPublic, isAuthenticated, pathname, router]);

  if (isPublic) return <>{children}</>;
  // ⚠️ 读回完成前 / 正在跳登录页时什么都不画 —— 画了就是一闪而过的空首页
  if (!hydrated || !isAuthenticated) return <div className="min-h-dvh bg-surface" />;

  return (
    <div className="min-h-dvh bg-surface">
      <TopBar pathname={pathname} />
      {/* 窄屏给底栏让出高度 (含 iPhone 底部安全区) */}
      <main className="min-w-0 pb-[calc(3.5rem+env(safe-area-inset-bottom))] min-[600px]:pb-0">{children}</main>
      <BottomBar pathname={pathname} />
    </div>
  );
}

function TopBar({ pathname }: { pathname: string }) {
  const t = useTranslations("tabs");
  const current = activeTab(pathname);
  const user = useAuthStore((s) => s.user);
  const initial = (user?.name || user?.username || "?").slice(0, 1).toUpperCase();
  // 「我」放在最右边的头像上, 不和内容类 tab 挤在一排
  const contentTabs = TABS.filter((tab) => tab.key !== "me");
  return (
    <header className="sticky top-0 z-20 hidden h-14 items-center gap-6 border-b-[0.5px] border-line bg-surface/95 px-8 backdrop-blur min-[600px]:flex">
      <Link href="/" className="flex items-center gap-2">
        <img src="/logo-512.png" alt="" className="size-7" />
        <span className="font-serif text-section font-black text-ink">Geass</span>
      </Link>
      <nav aria-label={t("label")} className="flex h-full items-stretch gap-1">
        {contentTabs.map(({ key, href }) => {
          const selected = current === key;
          return (
            <Link
              key={key}
              href={href}
              aria-current={selected ? "page" : undefined}
              className={cn(
                "flex items-center border-b-2 px-3 text-row-title transition-colors",
                selected ? "border-accent font-semibold text-ink" : "border-transparent text-muted hover:text-ink",
              )}
            >
              {t(key)}
            </Link>
          );
        })}
      </nav>
      <span className="flex-1" />
      <Link
        href="/me"
        aria-label={t("me")}
        aria-current={current === "me" ? "page" : undefined}
        className={cn(
          "flex size-8 items-center justify-center rounded-full bg-sunken text-caption font-semibold text-ink",
          current === "me" && "ring-2 ring-accent",
        )}
      >
        {initial}
      </Link>
    </header>
  );
}

function BottomBar({ pathname }: { pathname: string }) {
  const t = useTranslations("tabs");
  const current = activeTab(pathname);
  return (
    <nav
      aria-label={t("label")}
      className="fixed inset-x-0 bottom-0 z-20 flex border-t-[0.5px] border-line bg-raised pb-[env(safe-area-inset-bottom)] min-[600px]:hidden"
    >
      {TABS.map(({ key, href, icon: Icon }) => {
        const selected = current === key;
        return (
          <Link
            key={key}
            href={href}
            aria-current={selected ? "page" : undefined}
            className={cn(
              "flex h-14 flex-1 flex-col items-center justify-center gap-0.5 text-card-sub",
              selected ? "text-ink" : "text-muted",
            )}
          >
            <Icon className={cn("size-5", selected && "text-accent")} strokeWidth={selected ? 2.2 : 1.8} />
            <span>{t(key)}</span>
          </Link>
        );
      })}
    </nav>
  );
}
