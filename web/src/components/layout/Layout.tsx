"use client";

import { ReactNode } from "react";
import { usePathname } from "next/navigation";
import { Navbar } from "@/components/navigation";
import { MusicPlayerProvider } from "@/context/MusicPlayerContext";
import { MusicFloatingPlayer } from "@/components/music";
import { ErrorBoundary } from "@/components/ErrorBoundary";

interface LayoutProps {
  children: ReactNode;
}

export function Layout({ children }: LayoutProps) {
  const pathname = usePathname();

  // Hide footer on music page (has fixed player bar at bottom)
  const hideFooter = pathname === "/music";
  const isPlayerPage = pathname.startsWith("/player");
  const isMusicPage = pathname === "/music";

  // Show floating player on pages other than /music and /player
  const showFloatingPlayer = !isMusicPage && !isPlayerPage;

  return (
    <MusicPlayerProvider>
      <div className="min-h-screen flex flex-col bg-gray-50 dark:bg-gray-900">
        {!isPlayerPage && <Navbar />}
        <main className={`flex-1 ${isPlayerPage ? '' : 'pt-16'}`}>
          <ErrorBoundary>{children}</ErrorBoundary>
        </main>
        {showFloatingPlayer && <MusicFloatingPlayer />}
        {!hideFooter && !isPlayerPage && (
          <footer className="py-6 text-center text-sm text-gray-500 dark:text-gray-400 border-t border-gray-200 dark:border-gray-800">
            <p>&copy; {new Date().getFullYear()} Geass Media Platform v1.4.6</p>
          </footer>
        )}
      </div>
    </MusicPlayerProvider>
  );
}
