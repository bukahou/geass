"use client";

import { useState, useCallback, useEffect } from "react";
import { useRouter } from "next/navigation";
import { useAuthStore, useHasRole } from "@/store/authStore";
import { LoginModal } from "./LoginModal";
import { RegisterModal } from "./RegisterModal";

type FallbackMode = "hide" | "login-modal" | "redirect";

interface AuthGuardProps {
  children: React.ReactNode;
  fallback?: FallbackMode;
  requiredRole?: number; // 0=游客, 1=user, 2=vip, 3=admin
  redirectTo?: string;
}

/**
 * 认证守卫组件
 *
 * @example
 * // 隐藏私有导航 (未登录不显示)
 * <AuthGuard fallback="hide">
 *   <NavLink href="/video">视频</NavLink>
 * </AuthGuard>
 *
 * @example
 * // 收藏按钮 (点击时弹登录框)
 * <AuthGuard fallback="login-modal">
 *   <FavoriteButton />
 * </AuthGuard>
 *
 * @example
 * // 私有页面 (未登录跳转首页)
 * <AuthGuard fallback="redirect" redirectTo="/">
 *   <HistoryPage />
 * </AuthGuard>
 */
export function AuthGuard({
  children,
  fallback = "hide",
  requiredRole = 1,
  redirectTo = "/",
}: AuthGuardProps) {
  const router = useRouter();
  const { isAuthenticated } = useAuthStore();
  const hasRole = useHasRole(requiredRole);

  const [showLoginModal, setShowLoginModal] = useState(false);
  const [showRegisterModal, setShowRegisterModal] = useState(false);

  // 权限检查
  const hasPermission = isAuthenticated && hasRole;

  // 处理重定向
  useEffect(() => {
    if (fallback === "redirect" && !hasPermission) {
      router.push(redirectTo);
    }
  }, [fallback, hasPermission, redirectTo, router]);

  // 切换到登录
  const handleSwitchToLogin = useCallback(() => {
    setShowRegisterModal(false);
    setShowLoginModal(true);
  }, []);

  // 切换到注册
  const handleSwitchToRegister = useCallback(() => {
    setShowLoginModal(false);
    setShowRegisterModal(true);
  }, []);

  // 关闭弹窗
  const handleCloseModals = useCallback(() => {
    setShowLoginModal(false);
    setShowRegisterModal(false);
  }, []);

  // 根据 fallback 模式处理
  if (!hasPermission) {
    switch (fallback) {
      case "hide":
        // 直接隐藏
        return null;

      case "redirect":
        // 显示加载状态 (正在跳转)
        return null;

      case "login-modal":
        // 渲染可点击的包装器，点击时弹出登录框
        return (
          <>
            <div
              onClick={() => setShowLoginModal(true)}
              className="cursor-pointer"
            >
              {children}
            </div>

            <LoginModal
              isOpen={showLoginModal}
              onClose={handleCloseModals}
              onSwitchToRegister={handleSwitchToRegister}
            />

            <RegisterModal
              isOpen={showRegisterModal}
              onClose={handleCloseModals}
              onSwitchToLogin={handleSwitchToLogin}
            />
          </>
        );
    }
  }

  // 有权限，正常渲染
  return <>{children}</>;
}

export default AuthGuard;
