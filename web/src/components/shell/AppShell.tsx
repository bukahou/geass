"use client";

/**
 * 全站外壳: 左边栏 + 顶栏 + 内容 (+ 页脚) + 播放条 + 搜索面板 + 提示 + 登录门。
 *
 * ⭐ 以访客状态为准: 打开就是内容; 「我的」与私密区要登录, 其余访客都能看、能听
 *   (网关对浏览类接口是【可选登录】)。登录不换版面, 只在内容上多几个记号。
 * ⭐ 播放条挂在外壳上: 切换页面它不卸载, 音乐不中断。
 * ⭐ 私密区 (/private/*) 把 <html data-domain> 写成 private —— 强调色换成紫, 一眼知道在哪一边;
 *   有私密权限时左边栏与页脚换成私密的 (private/shell), 像单独一间屋子。没有权限的人看到的仍是公开的外壳 + 权限页。
 * ⭐ 后台 (/admin/*) 有自己的左边栏与顶栏, 随后台的页面下载 (app/admin/layout) —— 这里只把主站的那几件收起来。
 * ⚠️ 登录门是【渲染上的】门, 不是安全边界 —— 真正的门禁在网关。
 */
import { usePathname, useRouter, useSelectedLayoutSegment } from "next/navigation";
import { Suspense, useEffect, type ReactNode } from "react";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";
import { usePlayerStore } from "@/store/playerStore";
import { cn } from "@/components/desk/cn";
import { CardShapesProvider } from "@/components/browse/ShapedCard";
import { PlayerBar } from "@/components/music/PlayerBar";
import { privateCardShapes } from "@/components/private/cards/shapes";
import { installAddressCover, leaveForLogin } from "@/components/private/coveredAddress";
import { PrivateFooter } from "@/components/private/shell/PrivateFooter";
import { PrivateSideNav } from "@/components/private/shell/PrivateSideNav";
import { MediaMutex } from "./MediaMutex";
import { SearchPalette } from "./SearchPalette";
import { Toaster } from "./Toaster";
import { clearBootMarks } from "./bootMarks";
import { useChrome } from "./chrome";
import { Footer } from "./Footer";
import { SideBar } from "./SideBar";
import { TopBar } from "./TopBar";
import { PERM_ADULT, PERM_USER_MANAGE, isAdminPath, loginHref, requiresLogin } from "./routes";
import { useSearchUi } from "./searchUi";
import { usePermissions } from "./usePermissions";
import { useProfileSync } from "./useProfileSync";
import s from "./Shell.module.css";

/** 外壳之外的路径 —— 第三方登录回调: 一闪而过的中转页, 不带导航 */
const BARE_PATHS = ["/auth/callback"];

/** Next 给「没有匹配到任何页面」用的那一段 (app/not-found.tsx) */
const NOT_FOUND_SEGMENT = "/_not-found";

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
  const adminPath = isAdminPath(pathname);
  const adminRoom = adminPath && isAuthenticated && can(PERM_USER_MANAGE);
  // 读回登录态之前不知道该用哪一套外壳: 后台先都不画, 免得主站的左边栏闪一下
  // ⚠️ 地址下没有页面时, 网页是预先做好的「找不到」(做的时候不知道地址): 首帧照它那样画, 否则与服务端的对不上。
  //   没登录的照旧在读回登录态之后去登录
  const noPage = useSelectedLayoutSegment() === NOT_FOUND_SEGMENT;
  const ownChrome = adminRoom || (adminPath && !hydrated && !noPage);

  // 从公开的页面进私密区的那一跳也要管到, 所以装在外壳上
  useEffect(installAddressCover, []);

  // 首帧标记只管到这里, 之后各处都看 authStore
  useEffect(() => {
    if (hydrated) clearBootMarks();
  }, [hydrated]);

  // 私密区换强调色; 后台多几个自己的变量 (styles/admin.css)
  useEffect(() => {
    const root = document.documentElement;
    if (pathname.startsWith("/private")) root.dataset.domain = "private";
    else if (adminRoom) root.dataset.domain = "admin";
    else delete root.dataset.domain;
  }, [pathname, adminRoom]);

  // 按 "/" 打开搜索面板; 正在输入时不触发。后台里不开: 那是主站的搜索
  useEffect(() => {
    if (adminRoom) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const el = e.target as HTMLElement | null;
      if (el && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName))) return;
      e.preventDefault();
      openSearch(true);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [openSearch, adminRoom]);

  useEffect(() => {
    if (!hydrated || !needsLogin || isAuthenticated) return;
    // ⭐ 带上原路径与查询参数, 登录后回到这里而不是首页 (收藏的后台地址里带着筛选条件)。私密区的词不写进登录页的网址
    router.replace(loginHref(leaveForLogin()));
  }, [hydrated, needsLogin, isAuthenticated, pathname, router]);

  if (bare) return <>{children}</>;

  // ⚠️ 要登录的页面: 读回完成前 / 正在跳登录页时内容区什么都不画 —— 画了就是一闪而过的空页面
  const holding = needsLogin && !noPage && (!hydrated || !isAuthenticated);
  return (
    // ⭐ 外壳是组装点: 私密的两种卡在这里注入给通用的 ShapedCard (搜索面板也在外壳里, 所以包在最外层);
    //   公开的领域用不到这两种样子, 注入了也不影响。
    <CardShapesProvider value={privateCardShapes}>
      <Suspense>
        {!ownChrome && (privateRoom ? <PrivateSideNav /> : <SideBar />)}
        {!ownChrome && <TopBar />}
      </Suspense>
      <main className={cn(s.page, playerOn && s.withDock)}>
        {holding ? <div className={s.blank} /> : <div className={s.content}>{children}</div>}
        {!holding && !barePage && !ownChrome && (privateRoom ? <PrivateFooter /> : <Footer />)}
      </main>
      <PlayerBar />
      <SearchPalette />
      <MediaMutex />
      <Toaster />
    </CardShapesProvider>
  );
}
