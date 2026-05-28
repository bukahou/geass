"use client";

import { useState, useEffect, useCallback } from "react";
import { X, User, Lock, Loader2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { register as registerApi } from "@/api/auth";

interface RegisterModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSwitchToLogin?: () => void;
  onSuccess?: () => void;
}

export function RegisterModal({
  isOpen,
  onClose,
  onSwitchToLogin,
  onSuccess,
}: RegisterModalProps) {
  const t = useTranslations("auth");

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState("");
  const [isLoading, setIsLoading] = useState(false);

  // 重置表单
  const resetForm = useCallback(() => {
    setUsername("");
    setPassword("");
    setConfirmPassword("");
    setError("");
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

  // 处理注册
  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");

    // 验证
    if (!username.trim()) {
      setError(t("usernameRequired"));
      return;
    }
    if (username.length < 3) {
      setError(t("usernameTooShort"));
      return;
    }
    if (!password.trim()) {
      setError(t("passwordRequired"));
      return;
    }
    if (password.length < 6) {
      setError(t("passwordTooShort"));
      return;
    }
    if (password !== confirmPassword) {
      setError(t("passwordMismatch"));
      return;
    }

    setIsLoading(true);

    try {
      await registerApi({ username, password });
      // 注册成功 (失败会抛错, 进 catch); 不自动登录, 切到登录框
      onSuccess?.();
      onSwitchToLogin?.();
    } catch (e) {
      setError(e instanceof Error ? e.message : t("networkError"));
    } finally {
      setIsLoading(false);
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
          {/* 标题 */}
          <h2 className="text-2xl font-bold text-center mb-2
                         text-gray-800 dark:text-gray-100">
            {t("register")}
          </h2>
          <p className="text-sm text-center text-gray-500 dark:text-gray-400 mb-6">
            {t("createAccount")}
          </p>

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

            {/* 确认密码 */}
            <div className="relative">
              <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5
                               text-gray-400" />
              <input
                type="password"
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                placeholder={t("confirmPassword")}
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

            {/* 注册按钮 */}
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
                  {t("registering")}
                </>
              ) : (
                t("registerButton")
              )}
            </button>
          </form>

          {/* 登录链接 */}
          {onSwitchToLogin && (
            <div className="mt-6 text-center text-sm text-gray-500 dark:text-gray-400">
              {t("hasAccount")}{" "}
              <button
                onClick={onSwitchToLogin}
                className="text-purple-500 hover:text-purple-600 font-medium"
              >
                {t("login")}
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

export default RegisterModal;
