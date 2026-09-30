"use client";

/**
 * 全站外壳: 导航 + 登录门。真理源: iOS `DeskRootView` / `DeskNavigation`。
 *
 * # 导航的两种形态 (断点照 iOS)
 *   < 600px   底栏 (手机, 拇指够得着)
 *   ≥ 600px   左侧 76px 的竖栏 (rail) —— 宽屏把导航放在侧边, 内容区拿到整个高度
 * ⭐ 选中项的图标是琥珀色 —— iOS 同款。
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
    <div className="flex min-h-dvh bg-surface">
      <SideRail pathname={pathname} />
      {/* 窄屏给底栏让出高度 (含 iPhone 底部安全区) */}
      <main className="min-w-0 flex-1 pb-[calc(3.5rem+env(safe-area-inset-bottom))] min-[600px]:pb-0">
        {children}
      </main>
      <BottomBar pathname={pathname} />
    </div>
  );
}

function SideRail({ pathname }: { pathname: string }) {
  const t = useTranslations("tabs");
  const current = activeTab(pathname);
  return (
    <nav
      aria-label={t("label")}
      className="sticky top-0 hidden h-dvh w-[76px] shrink-0 flex-col items-center gap-1 border-r-[0.5px] border-line py-4 min-[600px]:flex"
    >
      <img src="/logo-512.png" alt="Geass" className="mb-4 size-8 opacity-80" />
      {TABS.map(({ key, href, icon: Icon }) => {
        const selected = current === key;
        return (
          <Link
            key={key}
            href={href}
            aria-current={selected ? "page" : undefined}
            className={cn(
              "flex w-16 flex-col items-center gap-1 rounded-panel py-2 text-card-sub transition-colors",
              selected ? "bg-sunken text-ink" : "text-muted hover:text-ink",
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
