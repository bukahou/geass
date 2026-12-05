"use client";

/**
 * 全站外壳: 左边栏 + 顶栏 + 内容 (+ 页脚) + 播放条 + 搜索面板 + 提示 + 登录门。
 *
 * ⭐ 以访客状态为准: 打开就是内容; 「我的」与私密区要登录, 其余访客都能看、能听
 *   (网关对浏览类接口是【可选登录】)。登录不换版面, 只在内容上多几个记号。
 * ⭐ 播放条挂在外壳上: 切换页面它不卸载, 音乐不中断。
 * ⭐ 私密区 (/private/*) 把 <html data-domain> 写成 private —— 强调色换成紫, 一眼知道在哪一边;
 *   有私密权限时左边栏与页脚换成私密的 (private/shell), 像单独一间屋子。没有权限的人看到的仍是公开的外壳 + 权限页。
 * ⚠️ 登录门是【渲染上的】门, 不是安全边界 —— 真正的门禁在网关。
 */
import { usePathname, useRouter } from "next/navigation";
import { Suspense, useEffect, type ReactNode } from "react";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";
import { usePlayerStore } from "@/store/playerStore";
import { cn } from "@/components/desk/cn";
import { CardShapesProvider } from "@/components/browse/ShapedCard";
import { PlayerBar } from "@/components/music/PlayerBar";
import { privateCardShapes } from "@/components/private/cards/shapes";
import { PrivateFooter } from "@/components/private/shell/PrivateFooter";
import { PrivateSideNav } from "@/components/private/shell/PrivateSideNav";
import { MediaMutex } from "./MediaMutex";
import { SearchPalette } from "./SearchPalette";
import { Toaster } from "./Toaster";
import { useChrome } from "./chrome";
import { Footer } from "./Footer";
import { SideBar } from "./SideBar";
import { TopBar } from "./TopBar";
import { PERM_ADULT, loginHref, requiresLogin } from "./routes";
import { useSearchUi } from "./searchUi";
import { usePermissions } from "./usePermissions";
import { useProfileSync } from "./useProfileSync";
import s from "./Shell.module.css";

/** 外壳之外的路径 —— 第三方登录回调: 一闪而过的中转页, 不带导航 */
const BARE_PATHS = ["/auth/callback"];

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const hydrated = useAuthHydrated();
  const isAuthenticated = useAuthStore((st) => st.isAuthenticated);
  // 资料 (含权限) 与服务端对齐: 打开时一次, 切回标签页时再取 —— 管理员改了权限不必重新登录
  useProfileSync();
  const bare = BARE_PATHS.some((p) => pathname === p || pathname.startsWith(`${p}/`));
  const needsLogin = requiresLogin(pathname);
  const playerOn = usePlayerStore((st) => st.queue.length > 0);
  const openSearch = useSearchUi((st) => st.setOpen);
  const barePage = useChrome((st) => st.bare);
  const can = usePermissions();
  const privateRoom = pathname.startsWith("/private") && isAuthenticated && can(PERM_ADULT);

  // 私密区换强调色
  useEffect(() => {
    const root = document.documentElement;
    if (pathname.startsWith("/private")) root.dataset.domain = "private";
    else delete root.dataset.domain;
  }, [pathname]);

  // 任何页面按 "/" 打开搜索面板; 正在输入时不触发
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const el = e.target as HTMLElement | null;
      if (el && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName))) return;
      e.preventDefault();
      openSearch(true);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [openSearch]);

  useEffect(() => {
    if (!hydrated || !needsLogin || isAuthenticated) return;
    // ⭐ 带上原路径, 登录后回到这里而不是首页
    router.replace(loginHref(pathname));
  }, [hydrated, needsLogin, isAuthenticated, pathname, router]);

  if (bare) return <>{children}</>;

  // ⚠️ 要登录的页面: 读回完成前 / 正在跳登录页时内容区什么都不画 —— 画了就是一闪而过的空页面
  const holding = needsLogin && (!hydrated || !isAuthenticated);
  return (
    // ⭐ 外壳是组装点: 私密的两种卡在这里注入给通用的 ShapedCard (搜索面板也在外壳里, 所以包在最外层);
    //   公开的领域用不到这两种样子, 注入了也不影响。
    <CardShapesProvider value={privateCardShapes}>
      <Suspense>
        {privateRoom ? <PrivateSideNav /> : <SideBar />}
        <TopBar />
      </Suspense>
      <main className={cn(s.page, playerOn && s.withDock)}>
        {holding ? <div className={s.blank} /> : <div className={s.content}>{children}</div>}
        {!holding && !barePage && (privateRoom ? <PrivateFooter /> : <Footer />)}
      </main>
      <PlayerBar />
      <SearchPalette />
      <MediaMutex />
      <Toaster />
    </CardShapesProvider>
  );
}
