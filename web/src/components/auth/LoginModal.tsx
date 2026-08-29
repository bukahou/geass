"use client";

import { useState, useEffect, useCallback } from "react";
import { toUserMessage } from "@/api/core/error";
import { X, User, Lock, Loader2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { useAuthStore } from "@/store/authStore";
import { login as loginApi } from "@/api/auth";
import { apiConfig } from "@/api/core/config";
import { ForgotPasswordForm } from "./ForgotPasswordForm";

type LoginView = "login" | "forgot";

interface LoginModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSwitchToRegister?: () => void;
}

/**
 * 发起第三方登录。
 *
 * 用 <a href> 而不是 fetch —— 这是一次【浏览器导航】: 网关会 302 去 akasha,
 * akasha 再 302 去 Google, 转一圈才回来。XHR 跟不了这个链条, 而且中途要种
 * cookie、要显示 Google 的账号选择器, 都必须是真实的页面跳转。
 *
 * next 带上当前页面路径, 登录完成后回到用户原本在看的地方。
 */
function akashaLoginURL(): string {
  const next =
    typeof window !== "undefined" ? window.location.pathname + window.location.search : "/";
  return `${apiConfig.baseURL}/api/auth/oidc/start?next=${encodeURIComponent(next)}`;
}

export function LoginModal({
  isOpen,
  onClose,
  onSwitchToRegister,
}: LoginModalProps) {
  const t = useTranslations("auth");
  const { login, setLoading, isLoading } = useAuthStore();

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [view, setView] = useState<LoginView>("login");
  const [notice, setNotice] = useState(""); // 重置成功后的提示

  // 重置表单
  const resetForm = useCallback(() => {
    setUsername("");
    setPassword("");
    setError("");
    setView("login");
    setNotice("");
  }, []);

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

  // 关闭时重置
  useEffect(() => {
    if (!isOpen) {
      resetForm();
    }
  }, [isOpen, resetForm]);

  // 处理登录
  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");

    // 验证
    if (!username.trim()) {
      setError(t("usernameRequired"));
      return;
    }
    if (!password.trim()) {
      setError(t("passwordRequired"));
      return;
    }

    setLoading(true);

    try {
      const result = await loginApi({ username, password });
      // 登录成功 (失败会抛错, 进 catch)
      login(result.user, result.accessToken, result.refreshToken);
      onClose();
    } catch (e) {
      setError(toUserMessage(e, t("networkError"), t("errorTraceLabel")));
    } finally {
      setLoading(false);
    }
  };

  if (!isOpen) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center">
      {/* 遮罩 */}
      <div
        className="absolute inset-0 bg-black/50 backdrop-blur-sm"
        onClick={onClose}
      />

      {/* 弹窗 */}
      <div
        className="relative w-full max-w-md mx-4 bg-white dark:bg-gray-800
                   rounded-2xl shadow-2xl overflow-hidden
                   animate-in fade-in zoom-in-95 duration-200"
      >
        {/* 头部渐变装饰 */}
        <div className="h-2 bg-gradient-to-r from-purple-500 to-red-500" />

        {/* 关闭按钮 */}
        <button
          onClick={onClose}
          className="absolute top-4 right-4 p-2 rounded-full
                     text-gray-400 hover:text-gray-600 dark:hover:text-gray-300
                     hover:bg-gray-100 dark:hover:bg-gray-700
                     transition-colors"
        >
          <X className="w-5 h-5" />
        </button>

        {/* 内容 */}
        <div className="p-8">
          {view === "forgot" ? (
            <ForgotPasswordForm
              onBack={() => setView("login")}
              onSuccess={() => {
                setView("login");
                setNotice(t("resetSuccess"));
              }}
            />
          ) : (
          <>
          {/* 标题 */}
          <h2 className="text-2xl font-bold text-center mb-2
                         text-gray-800 dark:text-gray-100">
            {t("login")}
          </h2>
          <p className="text-sm text-center text-gray-500 dark:text-gray-400 mb-6">
            {t("welcomeBack")}
          </p>

          {/* 重置成功提示 */}
          {notice && (
            <div className="mb-4 p-3 rounded-lg bg-green-50 dark:bg-green-900/20
                            text-green-600 dark:text-green-400 text-sm text-center">
              {notice}
            </div>
          )}

          {/* 表单 */}
          <form onSubmit={handleSubmit} className="space-y-4">
            {/* 用户名 */}
            <div className="relative">
              <User className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5
                               text-gray-400" />
              <input
                type="text"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder={t("username")}
                className="w-full pl-10 pr-4 py-3 rounded-lg
                           bg-gray-50 dark:bg-gray-700
                           border border-gray-200 dark:border-gray-600
                           text-gray-800 dark:text-gray-100
                           placeholder:text-gray-400 dark:placeholder:text-gray-500
                           focus:outline-none focus:ring-2 focus:ring-purple-500/50
                           focus:border-purple-500
                           transition-colors"
                disabled={isLoading}
              />
            </div>

            {/* 密码 */}
            <div className="relative">
              <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5
                               text-gray-400" />
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={t("password")}
                className="w-full pl-10 pr-4 py-3 rounded-lg
                           bg-gray-50 dark:bg-gray-700
                           border border-gray-200 dark:border-gray-600
                           text-gray-800 dark:text-gray-100
                           placeholder:text-gray-400 dark:placeholder:text-gray-500
                           focus:outline-none focus:ring-2 focus:ring-purple-500/50
                           focus:border-purple-500
                           transition-colors"
                disabled={isLoading}
              />
            </div>

            {/* 错误提示 */}
            {error && (
              <div className="p-3 rounded-lg bg-red-50 dark:bg-red-900/20
                              text-red-600 dark:text-red-400 text-sm text-center">
                {error}
              </div>
            )}

            {/* 登录按钮 */}
            <button
              type="submit"
              disabled={isLoading}
              className="w-full py-3 rounded-lg font-medium text-white
                         bg-gradient-to-r from-purple-500 to-red-500
                         hover:from-purple-600 hover:to-red-600
                         disabled:opacity-50 disabled:cursor-not-allowed
                         transition-all duration-200
                         flex items-center justify-center gap-2"
            >
              {isLoading ? (
                <>
                  <Loader2 className="w-5 h-5 animate-spin" />
                  {t("logging")}
                </>
              ) : (
                t("loginButton")
              )}
            </button>
          </form>

          {/* 第三方登录 (akasha 身份中枢) */}
          <div className="mt-5">
            <div className="flex items-center gap-3">
              <span className="h-px flex-1 bg-gray-200 dark:bg-white/10" />
              <span className="text-xs text-gray-400 dark:text-gray-500">或</span>
              <span className="h-px flex-1 bg-gray-200 dark:bg-white/10" />
            </div>
            <a
              href={akashaLoginURL()}
              className="mt-4 flex h-11 w-full items-center justify-center rounded-lg border border-gray-200 text-sm font-medium text-gray-700 transition hover:bg-gray-50 dark:border-white/15 dark:text-gray-200 dark:hover:bg-white/5"
            >
              使用 Akasha 账号登录
            </a>
          </div>

          {/* 忘记密码 */}
          <div className="mt-4 text-center">
            <button
              onClick={() => {
                setError("");
                setNotice("");
                setView("forgot");
              }}
              className="text-sm text-gray-500 dark:text-gray-400 hover:text-purple-500"
            >
              {t("forgotPassword")}
            </button>
          </div>

          {/* 注册链接 */}
          {onSwitchToRegister && (
            <div className="mt-3 text-center text-sm text-gray-500 dark:text-gray-400">
              {t("noAccount")}{" "}
              <button
                onClick={onSwitchToRegister}
                className="text-purple-500 hover:text-purple-600 font-medium"
              >
                {t("register")}
              </button>
            </div>
          )}
          </>
          )}
        </div>
      </div>
    </div>
  );
}

export default LoginModal;
