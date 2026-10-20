"use client";

/**
 * 全站外壳: 导航 + 登录门。
 *
 * # 顶部 (2026-10-10 按静态设计稿改版, 对照表 B1)
 *   横幅 (本领域海报墙) + 压在上面的导航行; 滚过横幅后紧凑顶栏滑出。作品页不放横幅。
 *   导航行: 左 视频 · 音乐 · 私密●   中 搜索   右 历史 · 收藏 · 在追 · 片单 · 头像 (贴视口两边)
 *   < 900px  横幅变矮、导航行只剩搜索与头像; 领域与"我"挪到底栏
 * ⭐ 私密入口只对有 content:adult 的人显示 —— 入口本身也是信息 ("这里有私密内容")。
 * ⭐ 当前领域用琥珀标出 (iOS 同款)。
 *
 * # 登录门 (免登录浏览, 用户 2026-10-11 裁定)
 * 访客能浏览、播放公开内容 (网关对浏览类接口是【可选登录】); 「我的」、私密区、今天一部要登录 (requiresLogin)。
 * 访客的顶栏: 个人入口换成「登录」; 作品页的收藏 / 在追点了去登录, 登录完回到原页。
 * 登录 / 注册 / 找回密码 / 第三方登录回调页在外壳之外, 不带导航。
 * ⚠️ 这是【渲染上的】门, 不是安全边界 —— 真正的门禁在网关。
 */
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { LogIn, UserRound } from "lucide-react";
import { useTranslations } from "next-intl";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";
import { cn } from "@/components/desk/cn";
import { SECTIONS, loginHref, requiresLogin, searchPathFor } from "./routes";
import { PlayerBar } from "@/components/music/PlayerBar";
import { MediaMutex } from "./MediaMutex";
import { usePlayerStore } from "@/store/playerStore";
import { usePermissions } from "./usePermissions";
import { Banner, type BannerKind } from "./Banner";
import { NavRow } from "./NavRow";
import { Toaster } from "./Toaster";
import { FloatDock } from "./FloatDock";
import { useProfileSync } from "./useProfileSync";

/** 门外的路径 —— 未登录也能看, 且不带导航 */
const PUBLIC_PATHS = ["/login", "/auth/callback"];

/** 作品 / 播放页: 不放横幅, 只用紧凑顶栏 —— 这一页的主角是播放器, 要在首屏里 */
const isWatchPath = (p: string) => /^\/(video|private)\/[a-z]+\/\d+$/.test(p);

function bannerKindOf(p: string): BannerKind {
  if (p.startsWith("/music")) return "music";
  if (p.startsWith("/private")) return "private";
  if (p.startsWith("/me")) return "me";
  if (p.startsWith("/search")) return "search";
  return "video";
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const hydrated = useAuthHydrated();
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  // 资料 (含权限) 与服务端对齐: 打开时一次, 切回标签页时再取 —— 管理员改了权限不必重新登录
  useProfileSync();
  const isPublic = PUBLIC_PATHS.some((p) => pathname === p || pathname.startsWith(`${p}/`));
  const needsLogin = requiresLogin(pathname);
  // 播放条出现时, 内容区底部再让出它的高度 (4rem), 免得最后一行被盖住
  const playerOn = usePlayerStore((s) => s.queue.length > 0);
  const watch = isWatchPath(pathname);
  const bannerRef = useRef<HTMLElement>(null);
  const [scrolled, setScrolled] = useState(false);

  // ⭐ 滚过横幅 → 紧凑顶栏从顶部滑出 (横幅不在视野时才需要它)
  useEffect(() => {
    const el = bannerRef.current;
    if (!el) return setScrolled(false);
    const io = new IntersectionObserver(([e]) => setScrolled(!e.isIntersecting), { rootMargin: "-8px 0px 0px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [pathname, hydrated, isAuthenticated]);

  // ⭐ 按 "/" 聚焦【当前看得见的】搜索框 (横幅里的或紧凑顶栏里的); 正在输入时不触发
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const el = e.target as HTMLElement | null;
      if (el && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName))) return;
      const which = watch || scrolled ? "bar" : "banner";
      const input = document.querySelector<HTMLInputElement>(`[data-global-search="${which}"]`);
      e.preventDefault();
      if (input && input.offsetParent !== null) input.focus();
      else router.push(searchPathFor(pathname));
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [router, watch, scrolled, pathname]);

  useEffect(() => {
    if (!hydrated || !needsLogin || isAuthenticated) return;
    // ⭐ 带上原路径, 登录后回到这里而不是首页
    router.replace(loginHref(pathname));
  }, [hydrated, needsLogin, isAuthenticated, pathname, router]);

  if (isPublic) return <>{children}</>;
  // ⚠️ 读回完成前 / 正在跳登录页时什么都不画 —— 画了就是一闪而过的空页面
  // ⚠️ 外壳【不铺底色】: 底色 (含深色的环境光) 在 body 上, 这里再铺一层就把它盖住了
  if (!hydrated || (needsLogin && !isAuthenticated)) return <div className="min-h-dvh" />;

  return (
    <div className="min-h-dvh">
      {watch ? (
        <header className="nav-bar solid">
          <NavRow pathname={pathname} variant="bar" />
        </header>
      ) : (
        <>
          <Banner ref={bannerRef} pathname={pathname} kind={bannerKindOf(pathname)} />
          <header className={cn("nav-bar sticky-reveal", scrolled && "shown")} aria-hidden={!scrolled}>
            <NavRow pathname={pathname} variant="bar" />
          </header>
        </>
      )}
      {/* 窄屏给底栏让出高度 (含 iPhone 底部安全区) */}
      <main
        className={cn(
          "min-w-0",
          playerOn
            ? "pb-[calc(7.5rem+env(safe-area-inset-bottom))] min-[900px]:pb-16"
            : "pb-[calc(3.5rem+env(safe-area-inset-bottom))] min-[900px]:pb-0",
        )}
      >
        {children}
      </main>
      {/* ⭐ 播放条挂在外壳上: 切换页面它不卸载, 音乐不中断 */}
      <PlayerBar />
      <MediaMutex />
      <FloatDock />
      <Toaster />
      <BottomBar pathname={pathname} />
    </div>
  );
}

/** 当前用户看得见的领域 (私密要权限) */
function useVisibleSections() {
  const can = usePermissions();
  return SECTIONS.filter((s) => !s.requires || can(s.requires));
}

function BottomBar({ pathname }: { pathname: string }) {
  const t = useTranslations("nav");
  const sections = useVisibleSections();
  const authed = useAuthStore((s) => s.isAuthenticated);
  const items = [
    ...sections.map((s) => ({ key: s.key, href: s.href, icon: s.icon, selected: s.owns(pathname) })),
    authed
      ? { key: "me" as const, href: "/me", icon: UserRound, selected: pathname.startsWith("/me") }
      : { key: "login" as const, href: loginHref(pathname), icon: LogIn, selected: false },
  ];
  return (
    <nav
      aria-label={t("label")}
      className="fixed inset-x-0 bottom-0 z-20 flex border-t-[0.5px] border-line bg-raised pb-[env(safe-area-inset-bottom)] min-[900px]:hidden"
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
