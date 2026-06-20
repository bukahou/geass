"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Home,
  Film,
  Video,
  Music,
  Menu,
  User,
  Heart,
  Clock,
  LogOut,
  ChevronDown,
  PlayCircle,
  Tv,
  Box,
  Clapperboard,
} from "lucide-react";
import { useState, useCallback, useRef, useEffect } from "react";
import { useTranslations } from "next-intl";
import { LanguageSwitcher } from "./LanguageSwitcher";
import { ThemeSwitcher } from "./ThemeSwitcher";
import { MobileSidebar } from "./MobileSidebar";
import { LoginModal, RegisterModal } from "@/components/auth";
import { SearchBox } from "@/components/search";
import { useAuthStore, useHasRole } from "@/store/authStore";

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
  { href: "/3d", icon: Box, key: "threed" as const },
  { href: "/clip", icon: Clapperboard, key: "clip" as const },
];

export function Navbar() {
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

  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);
  const [isUserMenuOpen, setIsUserMenuOpen] = useState(false);
  const [showLoginModal, setShowLoginModal] = useState(false);
  const [showRegisterModal, setShowRegisterModal] = useState(false);

  const userMenuRef = useRef<HTMLDivElement>(null);

  // 点击外部关闭用户菜单
  useEffect(() => {
    const handleClickOutside = (e: MouseEvent) => {
      if (
        userMenuRef.current &&
        !userMenuRef.current.contains(e.target as Node)
      ) {
        setIsUserMenuOpen(false);
      }
    };
    document.addEventListener("mousedown", handleClickOutside);
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, []);

  // 切换登录/注册
  const handleSwitchToLogin = useCallback(() => {
    setShowRegisterModal(false);
    setShowLoginModal(true);
  }, []);

  const handleSwitchToRegister = useCallback(() => {
    setShowLoginModal(false);
    setShowRegisterModal(true);
  }, []);

  const handleCloseModals = useCallback(() => {
    setShowLoginModal(false);
    setShowRegisterModal(false);
  }, []);

  // 登出
  const handleLogout = useCallback(() => {
    logout();
    setIsUserMenuOpen(false);
    router.push('/');
  }, [logout, router]);

  // 渲染导航项
  const renderNavItem = (item: {
    href: string;
    icon: typeof Home;
    key: string;
  }) => {
    const Icon = item.icon;
    const isActive = pathname === item.href;
    return (
      <Link
        key={item.href}
        href={item.href}
        className={`flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-medium
                   transition-all duration-200
                   ${
                     isActive
                       ? "bg-purple-100 dark:bg-purple-900/30 text-purple-700 dark:text-purple-300"
                       : "text-gray-600 dark:text-gray-400 hover:bg-gray-100 dark:hover:bg-gray-800"
                   }`}
      >
        <Icon className="w-4 h-4" />
        <span>{tNav(item.key)}</span>
      </Link>
    );
  };

  return (
    <>
      <nav className="fixed top-0 left-0 right-0 z-50 glass border-b border-gray-200 dark:border-gray-800">
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
          <div className="flex items-center justify-between h-16">
            {/* Mobile menu button */}
            <button
              onClick={() => setIsMobileMenuOpen(true)}
              className="lg:hidden p-2 rounded-lg hover:bg-gray-100 dark:hover:bg-gray-800 transition-colors"
            >
              <Menu className="w-5 h-5 text-gray-600 dark:text-gray-400" />
            </button>

            {/* Logo */}
            <Link href="/" className="flex items-center gap-2 group">
              <img
                src="/favicon.png"
                alt="Geass"
                className="w-8 h-8 group-hover:scale-110 transition-transform"
              />
              <span className="text-xl font-bold gradient-text hidden sm:block">
                Geass
              </span>
            </Link>

            {/* Desktop Navigation */}
            <div className="hidden lg:flex items-center gap-1">
              {navItems.map(renderNavItem)}
            </div>

            {/* Right side controls */}
            <div className="flex items-center gap-2">
              {/* Search Box - Desktop */}
              <div className="hidden md:block">
                <SearchBox compact />
              </div>

              <LanguageSwitcher />
              <ThemeSwitcher />

              {/* 用户区域 */}
              {isAuthenticated && user ? (
                <div className="relative" ref={userMenuRef}>
                  <button
                    onClick={() => setIsUserMenuOpen(!isUserMenuOpen)}
                    className="flex items-center gap-2 px-3 py-1.5 rounded-lg
                               hover:bg-gray-100 dark:hover:bg-gray-800
                               transition-colors"
                  >
                    <div
                      className="w-7 h-7 rounded-full bg-gradient-to-br from-purple-500 to-red-500
                                    flex items-center justify-center text-white text-sm font-bold"
                    >
                      {user.name?.charAt(0) || user.username.charAt(0)}
                    </div>
                    <span className="hidden sm:block text-sm font-medium text-gray-700 dark:text-gray-300">
                      {user.name || user.username}
                    </span>
                    <ChevronDown className="w-4 h-4 text-gray-400" />
                  </button>

                  {/* 用户下拉菜单 */}
                  {isUserMenuOpen && (
                    <div
                      className="absolute right-0 top-full mt-2 w-48 py-2
                                    bg-white dark:bg-gray-800 rounded-xl shadow-xl
                                    border border-gray-200 dark:border-gray-700
                                    animate-in fade-in slide-in-from-top-2 duration-200"
                    >
                      <Link
                        href="/favorites"
                        onClick={() => setIsUserMenuOpen(false)}
                        className="flex items-center gap-3 px-4 py-2 text-sm
                                   text-gray-700 dark:text-gray-300
                                   hover:bg-gray-100 dark:hover:bg-gray-700"
                      >
                        <Heart className="w-4 h-4" />
                        {tNav("favorites")}
                      </Link>
                      <Link
                        href="/history"
                        onClick={() => setIsUserMenuOpen(false)}
                        className="flex items-center gap-3 px-4 py-2 text-sm
                                   text-gray-700 dark:text-gray-300
                                   hover:bg-gray-100 dark:hover:bg-gray-700"
                      >
                        <Clock className="w-4 h-4" />
                        {tNav("history")}
                      </Link>
                      <Link
                        href="/profile"
                        onClick={() => setIsUserMenuOpen(false)}
                        className="flex items-center gap-3 px-4 py-2 text-sm
                                   text-gray-700 dark:text-gray-300
                                   hover:bg-gray-100 dark:hover:bg-gray-700"
                      >
                        <User className="w-4 h-4" />
                        {tAuth("profile")}
                      </Link>
                      <div className="h-px bg-gray-200 dark:bg-gray-700 my-2" />
                      <button
                        onClick={handleLogout}
                        className="w-full flex items-center gap-3 px-4 py-2 text-sm
                                   text-red-600 dark:text-red-400
                                   hover:bg-red-50 dark:hover:bg-red-900/20"
                      >
                        <LogOut className="w-4 h-4" />
                        {tAuth("logout")}
                      </button>
                    </div>
                  )}
                </div>
              ) : (
                <button
                  onClick={() => setShowLoginModal(true)}
                  className="hidden sm:flex items-center gap-2 px-4 py-2 rounded-lg
                             text-sm font-medium text-white
                             bg-gradient-to-r from-purple-500 to-red-500
                             hover:from-purple-600 hover:to-red-600
                             transition-all duration-200"
                >
                  <User className="w-4 h-4" />
                  {tAuth("login")}
                </button>
              )}

              {/* Mobile login button (icon only) */}
              {!isAuthenticated && (
                <button
                  onClick={() => setShowLoginModal(true)}
                  className="sm:hidden p-2 rounded-lg
                             bg-gradient-to-r from-purple-500 to-red-500
                             text-white"
                >
                  <User className="w-5 h-5" />
                </button>
              )}
            </div>
          </div>
        </div>
      </nav>

      {/* Mobile Sidebar */}
      <MobileSidebar
        isOpen={isMobileMenuOpen}
        onClose={() => setIsMobileMenuOpen(false)}
        onLoginClick={() => setShowLoginModal(true)}
      />

      {/* Login Modal */}
      <LoginModal
        isOpen={showLoginModal}
        onClose={handleCloseModals}
        onSwitchToRegister={handleSwitchToRegister}
      />

      {/* Register Modal */}
      <RegisterModal
        isOpen={showRegisterModal}
        onClose={handleCloseModals}
        onSwitchToLogin={handleSwitchToLogin}
      />
    </>
  );
}
