"use client";

/**
 * 全站外壳: 导航 + 登录门。
 *
 * # 顶层按内容领域切 (方案 A, 见 routes.ts)
 *   ≥ 600px  顶栏: Geass · 视频 · 音乐 · 私密●       搜索 · 头像菜单
 *   < 600px  顶部一条细栏 (Logo + 搜索) + 底栏: 视频 · 音乐 · 私密 · 我
 * ⭐ 私密入口只对有 content:adult 的人显示 —— 入口本身也是信息 ("这里有私密内容")。
 * ⭐ 当前领域用琥珀标出 (iOS 同款)。
 *
 * # 登录门
 * v2 整棵子树都要求登录 (网关 RESTPublic* 里没有 /api/v2), 所以【整站】都在登录之后。
 * 只有登录页与第三方登录回调页在门外, 且它们不带导航。
 * ⚠️ 这是【渲染上的】门, 不是安全边界 —— 真正的门禁在网关。
 * ⏸ 免登录浏览公开内容: 用户 2026-09-30「先不管」, 需要网关先有"可选认证"层。
 */
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { Search, UserRound } from "lucide-react";
import { useTranslations } from "next-intl";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";
import { cn } from "@/components/desk/cn";
import { SECTIONS } from "./routes";
import { AccountMenu } from "./AccountMenu";
import { PlayerBar } from "@/components/music/PlayerBar";
import { usePlayerStore } from "@/store/playerStore";
import { usePermissions } from "./usePermissions";

/** 门外的路径 —— 未登录也能看, 且不带导航 */
const PUBLIC_PATHS = ["/login", "/register", "/forgot-password", "/auth/callback"];

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const hydrated = useAuthHydrated();
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const isPublic = PUBLIC_PATHS.some((p) => pathname === p || pathname.startsWith(`${p}/`));
  // 播放条出现时, 内容区底部再让出它的高度 (4rem), 免得最后一行被盖住
  const playerOn = usePlayerStore((s) => s.queue.length > 0);

  // ⭐ 按 "/" 跳到搜索 (网页的通行习惯); 正在输入框 / 可编辑区域里打字时不触发
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const el = e.target as HTMLElement | null;
      if (el && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName))) return;
      e.preventDefault();
      router.push("/search");
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [router]);

  useEffect(() => {
    if (!hydrated || isPublic || isAuthenticated) return;
    // ⭐ 带上原路径, 登录后回到这里而不是首页
    router.replace(`/login?next=${encodeURIComponent(pathname)}`);
  }, [hydrated, isPublic, isAuthenticated, pathname, router]);

  if (isPublic) return <>{children}</>;
  // ⚠️ 读回完成前 / 正在跳登录页时什么都不画 —— 画了就是一闪而过的空页面
  if (!hydrated || !isAuthenticated) return <div className="min-h-dvh bg-surface" />;

  return (
    <div className="min-h-dvh bg-surface">
      <TopBar pathname={pathname} />
      {/* 窄屏给底栏让出高度 (含 iPhone 底部安全区) */}
      <main
        className={cn(
          "min-w-0",
          playerOn
            ? "pb-[calc(7.5rem+env(safe-area-inset-bottom))] min-[600px]:pb-16"
            : "pb-[calc(3.5rem+env(safe-area-inset-bottom))] min-[600px]:pb-0",
        )}
      >
        {children}
      </main>
      {/* ⭐ 播放条挂在外壳上: 切换页面它不卸载, 音乐不中断 */}
      <PlayerBar />
      <BottomBar pathname={pathname} />
    </div>
  );
}

/** 当前用户看得见的领域 (私密要权限) */
function useVisibleSections() {
  const can = usePermissions();
  return SECTIONS.filter((s) => !s.requires || can(s.requires));
}

function TopBar({ pathname }: { pathname: string }) {
  const t = useTranslations("nav");
  const sections = useVisibleSections();
  return (
    <header className="sticky top-0 z-20 flex h-14 items-center gap-6 border-b-[0.5px] border-line bg-surface/95 px-4 backdrop-blur min-[900px]:px-8">
      <Link href="/" className="flex shrink-0 items-center gap-2">
        <img src="/logo-512.png" alt="" className="size-7" />
        <span className="font-serif text-section font-black text-ink">Geass</span>
      </Link>
      {/* 领域导航: 宽屏在顶栏, 窄屏挪到底栏 */}
      <nav aria-label={t("label")} className="hidden h-full items-stretch gap-1 min-[600px]:flex">
        {sections.map(({ key, href, owns }) => {
          const selected = owns(pathname);
          return (
            <Link
              key={key}
              href={href}
              aria-current={selected ? "page" : undefined}
              className={cn(
                "flex items-center gap-1.5 border-b-2 px-3 text-row-title transition-colors",
                selected ? "border-accent font-semibold text-ink" : "border-transparent text-muted hover:text-ink",
              )}
            >
              {key === "private" && <span aria-hidden className="size-1.5 rounded-full bg-restricted" />}
              {t(key)}
            </Link>
          );
        })}
      </nav>
      <span className="flex-1" />
      <Link
        href="/search"
        aria-label={t("search")}
        aria-current={pathname.startsWith("/search") ? "page" : undefined}
        className="rounded-full p-2 text-muted hover:bg-sunken hover:text-ink"
      >
        <Search className="size-5" />
      </Link>
      {/* 头像菜单只在宽屏; 窄屏的"我"在底栏 */}
      <div className="hidden min-[600px]:block">
        <AccountMenu />
      </div>
    </header>
  );
}

function BottomBar({ pathname }: { pathname: string }) {
  const t = useTranslations("nav");
  const sections = useVisibleSections();
  const items = [
    ...sections.map((s) => ({ key: s.key, href: s.href, icon: s.icon, selected: s.owns(pathname) })),
    { key: "me" as const, href: "/me", icon: UserRound, selected: pathname.startsWith("/me") },
  ];
  return (
    <nav
      aria-label={t("label")}
      className="fixed inset-x-0 bottom-0 z-20 flex border-t-[0.5px] border-line bg-raised pb-[env(safe-area-inset-bottom)] min-[600px]:hidden"
    >
      {items.map(({ key, href, icon: Icon, selected }) => (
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
      ))}
    </nav>
  );
}
