"use client";

/**
 * 全局布局 (腾讯视频式): 透明顶栏 + 左侧透明导航浮层 + 全宽内容。
 * - TopBar: fixed 透明 (滚动切实底); SideNav: lg+ fixed 左侧 (w-44 渐变浮层)
 * - main lg 加 pl-44 让位; Hero 页面组件用 -ml-44 破出全宽 (侧栏浮其上)
 * - Hero 路由 (首页/6 资源页) 内容顶到屏幕顶; 其余路由 pt-20 让出顶栏
 */
import { ReactNode } from "react";
import { usePathname } from "next/navigation";
import { TopBar } from "@/components/navigation/TopBar";
import { SideNav } from "@/components/navigation/SideNav";
import { MusicPlayerProvider } from "@/context/MusicPlayerContext";
import { MusicFloatingPlayer } from "@/components/music";
import { ErrorBoundary } from "@/components/ErrorBoundary";

interface LayoutProps {
  children: ReactNode;
}

/** 顶部有 Hero 大图的路由: 内容顶到屏幕顶, 透明顶栏浮其上 */
const HERO_ROUTES = new Set(["/", "/anime", "/drama", "/av", "/ura-anime", "/3d", "/clip"]);

export function Layout({ children }: LayoutProps) {
  const pathname = usePathname();

  const isPlayerPage = pathname.startsWith("/player");
  const isMusicPage = pathname === "/music";
  const hasHero = HERO_ROUTES.has(pathname);
  const showFloatingPlayer = !isMusicPage && !isPlayerPage;

  return (
    <MusicPlayerProvider>
      <div className="min-h-screen flex flex-col bg-neutral-950">
        {!isPlayerPage && <TopBar />}
        {!isPlayerPage && <SideNav />}
        <main
          className={`flex-1 ${isPlayerPage ? "" : "lg:pl-44"} ${!isPlayerPage && !hasHero ? "pt-20" : ""}`}
        >
          <ErrorBoundary>{children}</ErrorBoundary>
        </main>
        {showFloatingPlayer && <MusicFloatingPlayer />}
        {!isMusicPage && !isPlayerPage && (
          <footer className="py-6 text-center text-sm text-neutral-600 border-t border-white/5 lg:pl-44">
            <p>&copy; {new Date().getFullYear()} Geass Media Platform v1.5.0</p>
          </footer>
        )}
      </div>
    </MusicPlayerProvider>
  );
}
