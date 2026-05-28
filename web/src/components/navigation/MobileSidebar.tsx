"use client";

import { useEffect, useCallback } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  X,
  Home,
  Film,
  Video,
  Music,
  Heart,
  Clock,
  User,
  LogOut,
  PlayCircle,
  Tv,
} from "lucide-react";
import { useTranslations } from "next-intl";
import { useAuthStore, useHasRole } from "@/store/authStore";

interface MobileSidebarProps {
  isOpen: boolean;
  onClose: () => void;
  onLoginClick: () => void;
}

// 基础公开导航
const baseNavItems = [
  { href: "/", icon: Home, key: "home" as const },
  { href: "/anime", icon: Film, key: "anime" as const },
  { href: "/drama", icon: Tv, key: "drama" as const },
  { href: "/music", icon: Music, key: "music" as const },
];

// 需要 role >= 2 的导航 (成人内容)
const adultNavItems = [
  { href: "/av", icon: Video, key: "av" as const },
  { href: "/ura-anime", icon: PlayCircle, key: "uraAnime" as const },
];

// 用户菜单
const userMenuItems = [
  { href: "/favorites", icon: Heart, key: "favorites" as const },
  { href: "/history", icon: Clock, key: "history" as const },
  { href: "/profile", icon: User, key: "profile" as const },
];

export function MobileSidebar({
  isOpen,
  onClose,
  onLoginClick,
}: MobileSidebarProps) {
  const pathname = usePathname();
  const router = useRouter();
  const tNav = useTranslations("nav");
  const tAuth = useTranslations("auth");
  const { isAuthenticated, user, logout } = useAuthStore();
  const hasAdultAccess = useHasRole(2);

  // 根据权限构建导航项
  const navItems = hasAdultAccess
    ? [...baseNavItems, ...adultNavItems]
    : baseNavItems;

  // ESC 关闭
  useEffect(() => {
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === "Escape" && isOpen) {
        onClose();
      }
    };
    window.addEventListener("keydown", handleEsc);
    return () => window.removeEventListener("keydown", handleEsc);
  }, [isOpen, onClose]);

  // 阻止滚动
  useEffect(() => {
    if (isOpen) {
      document.body.style.overflow = "hidden";
    } else {
      document.body.style.overflow = "";
    }
    return () => {
      document.body.style.overflow = "";
    };
  }, [isOpen]);

  // 处理导航点击
  const handleNavClick = useCallback(() => {
    onClose();
  }, [onClose]);

  // 处理登出
  const handleLogout = useCallback(() => {
    logout();
    onClose();
    router.push('/');
  }, [logout, onClose, router]);

  // 处理登录点击
  const handleLoginClick = useCallback(() => {
    onClose();
    onLoginClick();
  }, [onClose, onLoginClick]);

  // 渲染导航项
  const renderNavItem = (
    item: { href: string; icon: typeof Home; key: string },
    isActive: boolean
  ) => {
    const Icon = item.icon;
    return (
      <Link
        key={item.href}
        href={item.href}
        onClick={handleNavClick}
        className={`flex items-center gap-3 px-4 py-3 rounded-lg text-sm font-medium
                   transition-all duration-200
                   ${
                     isActive
                       ? "bg-purple-100 dark:bg-purple-900/30 text-purple-700 dark:text-purple-300"
                       : "text-gray-600 dark:text-gray-400 hover:bg-gray-100 dark:hover:bg-gray-800"
                   }`}
      >
        <Icon className="w-5 h-5" />
        <span>{tNav(item.key)}</span>
      </Link>
    );
  };

  if (!isOpen) return null;

  return (
    <div className="fixed inset-0 z-50 lg:hidden">
      {/* 遮罩 */}
      <div
        className="absolute inset-0 bg-black/50 backdrop-blur-sm
                   animate-in fade-in duration-300"
        onClick={onClose}
      />

      {/* 侧边栏 */}
      <div
        className="absolute left-0 top-0 bottom-0 w-72 max-w-[85vw]
                   bg-white dark:bg-gray-900 shadow-2xl
                   animate-in slide-in-from-left duration-300
                   flex flex-col"
      >
        {/* 头部 */}
        <div className="flex items-center justify-between p-4 border-b border-gray-200 dark:border-gray-800">
          <Link
            href="/"
            onClick={handleNavClick}
            className="flex items-center gap-2"
          >
            <img
              src="/favicon.png"
              alt="Geass"
              className="w-8 h-8"
            />
            <span className="text-xl font-bold gradient-text">Geass</span>
          </Link>
          <button
            onClick={onClose}
            className="p-2 rounded-lg hover:bg-gray-100 dark:hover:bg-gray-800 transition-colors"
          >
            <X className="w-5 h-5 text-gray-500" />
          </button>
        </div>

        {/* 用户信息 */}
        {isAuthenticated && user && (
          <div className="p-4 border-b border-gray-200 dark:border-gray-800">
            <div className="flex items-center gap-3">
              <div
                className="w-10 h-10 rounded-full bg-gradient-to-br from-purple-500 to-red-500
                              flex items-center justify-center text-white font-bold"
              >
                {user.name?.charAt(0) || user.username.charAt(0)}
              </div>
              <div>
                <p className="font-medium text-gray-800 dark:text-gray-200">
                  {user.name || user.username}
                </p>
                <p className="text-xs text-gray-500 dark:text-gray-400">
                  @{user.username}
                </p>
              </div>
            </div>
          </div>
        )}

        {/* 导航列表 */}
        <div className="flex-1 overflow-y-auto p-4 space-y-1">
          {/* 导航项（根据权限显示） */}
          {navItems.map((item) =>
            renderNavItem(item, pathname === item.href)
          )}

          {/* 用户菜单 (需登录) */}
          {isAuthenticated && (
            <>
              <div className="h-px bg-gray-200 dark:bg-gray-700 my-3" />
              {userMenuItems.map((item) =>
                renderNavItem(item, pathname === item.href)
              )}
            </>
          )}
        </div>

        {/* 底部按钮 */}
        <div className="p-4 border-t border-gray-200 dark:border-gray-800">
          {isAuthenticated ? (
            <button
              onClick={handleLogout}
              className="w-full flex items-center justify-center gap-2 px-4 py-3 rounded-lg
                         text-red-600 dark:text-red-400 font-medium
                         hover:bg-red-50 dark:hover:bg-red-900/20
                         transition-colors"
            >
              <LogOut className="w-5 h-5" />
              <span>{tAuth("logout")}</span>
            </button>
          ) : (
            <button
              onClick={handleLoginClick}
              className="w-full py-3 rounded-lg font-medium text-white
                         bg-gradient-to-r from-purple-500 to-red-500
                         hover:from-purple-600 hover:to-red-600
                         transition-all duration-200"
            >
              {tAuth("login")}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

export default MobileSidebar;
