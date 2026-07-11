"use client";

/**
 * 全局布局 (腾讯视频式): 透明顶栏 + 左侧透明导航浮层 + 全宽内容。
 * - TopBar: fixed 透明 (滚动切实底); SideNav: lg+ fixed 左侧 (w-44 渐变浮层)
 * - 所有页面统一 pt-16 (让出顶栏) + lg:pl-44 (让出侧栏), 无路由白名单
 * - 沉浸式 Hero 是组件级全局能力: 用 <FullBleed> 包裹即顶穿顶栏+破出侧栏 (见 FullBleed.tsx)
 */
import { ReactNode } from "react";
import { usePathname } from "next/navigation";
import { TopBar } from "@/components/navigation/TopBar";
import { SideNav } from "@/components/navigation/SideNav";
import { MobileTabBar } from "@/components/navigation/MobileTabBar";
import { GlobalSearchOverlay } from "@/components/search";
import { MusicPlayerProvider } from "@/context/MusicPlayerContext";
import { MusicFloatingPlayer } from "@/components/music";
import { ErrorBoundary } from "@/components/ErrorBoundary";

interface LayoutProps {
  children: ReactNode;
}

export function Layout({ children }: LayoutProps) {
  // trailingSlash 模式下生产 pathname 带尾斜杠 ("/music/") — 统一归一化再比较
  const pathname = (usePathname().replace(/\/$/, "") || "/");

  const isPlayerPage = pathname.startsWith("/player");
  const isMusicPage = pathname === "/music";
  const showFloatingPlayer = !isMusicPage && !isPlayerPage;

  return (
    <MusicPlayerProvider>
      <div className="min-h-screen flex flex-col bg-neutral-950">
        {!isPlayerPage && <TopBar />}
        {!isPlayerPage && <SideNav />}
        {/* 移动端: 底部让出 tab 栏高度 (h-14 + safe-area); 播放页无 chrome 全屏 */}
        <main className={`flex-1 ${isPlayerPage ? "" : "pt-16 lg:pl-44 pb-14 lg:pb-0"}`}>
          <ErrorBoundary>{children}</ErrorBoundary>
        </main>
        {showFloatingPlayer && <MusicFloatingPlayer />}
        {!isMusicPage && !isPlayerPage && (
          <footer className="py-6 text-center text-sm text-neutral-600 border-t border-white/5 lg:pl-44 pb-20 lg:pb-6">
            <p>&copy; {new Date().getFullYear()} Geass Media Platform v1.5.0</p>
          </footer>
        )}
        {!isPlayerPage && <MobileTabBar />}
        <GlobalSearchOverlay />
      </div>
    </MusicPlayerProvider>
  );
}
