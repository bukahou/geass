"use client";

import { useState, useCallback, useEffect } from "react";
import { useRouter } from "next/navigation";
import { useAuthStore, useHasPermission } from "@/store/authStore";
import { LoginModal } from "./LoginModal";
import { RegisterModal } from "./RegisterModal";

type FallbackMode = "hide" | "login-modal" | "redirect";

interface AuthGuardProps {
  children: React.ReactNode;
  fallback?: FallbackMode;
  /**
   * 需要的权限。null / 省略 = 只要求【已登录】。
   *
   * ⚠️ 从 requiredRole 数字换来 (2026-09-05)。旧的档位阶梯里
   * requiredRole=1 表示"登录即可", 而权限模型里"登录即可"就是 null ——
   * ⭐ 因为普通注册用户的权限集本来就是空的, 拿任何权限去要求他们都会失败。
   */
  requiredPermission?: string | null;
  redirectTo?: string;
}

/**
 * 认证守卫组件
 *
 * @example
 * // 隐藏私有导航 (未登录不显示)
 * <AuthGuard fallback="hide">
 *   <NavLink href="/av">AV</NavLink>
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
  requiredPermission = null,
  redirectTo = "/",
}: AuthGuardProps) {
  const router = useRouter();
  const { isAuthenticated } = useAuthStore();
  const hasPerm = useHasPermission(requiredPermission ?? "");

  const [showLoginModal, setShowLoginModal] = useState(false);
  const [showRegisterModal, setShowRegisterModal] = useState(false);

  // 权限检查
  // ⭐ requiredPermission 为 null 时只要求已登录 —— 普通用户权限集为空,
  // 若还要求某条权限, 所有普通用户都会被这道守卫挡在门外。
  const allowed = isAuthenticated && (requiredPermission === null || hasPerm);

  // 处理重定向
  useEffect(() => {
    if (fallback === "redirect" && !allowed) {
      router.push(redirectTo);
    }
  }, [fallback, allowed, redirectTo, router]);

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
  if (!allowed) {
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
