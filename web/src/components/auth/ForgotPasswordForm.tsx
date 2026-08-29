"use client";

/**
 * 忘记密码表单 (内嵌在 LoginModal 卡片里, 无独立 modal 外壳)。
 * 单页两步: 填邮箱 + 发验证码(60s倒计时) → 填验证码 + 新密码 + 确认 → 重置 → 回登录。
 * 防枚举: forgotPassword 对不存在的邮箱也返成功, 前端无从区分 (符合安全设计)。
 */
import { useState, useRef, useEffect, useCallback } from "react";
import { toUserMessage } from "@/api/core/error";
import { Mail, ShieldCheck, Lock, Loader2, ArrowLeft } from "lucide-react";
import { useTranslations } from "next-intl";
import { forgotPassword, resetPassword } from "@/api/auth";

const RESEND_SECONDS = 60;
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

interface ForgotPasswordFormProps {
  onBack: () => void;
  onSuccess: () => void; // 重置成功 → 通知 LoginModal 切回登录 + 提示
}

export function ForgotPasswordForm({ onBack, onSuccess }: ForgotPasswordFormProps) {
  const t = useTranslations("auth");

  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");

  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [isSending, setIsSending] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [countdown, setCountdown] = useState(0);

  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current) clearInterval(timerRef.current);
    };
  }, []);

  const startCountdown = useCallback(() => {
    setCountdown(RESEND_SECONDS);
    if (timerRef.current) clearInterval(timerRef.current);
    timerRef.current = setInterval(() => {
      setCountdown((c) => {
        if (c <= 1) {
          if (timerRef.current) clearInterval(timerRef.current);
          return 0;
        }
        return c - 1;
      });
    }, 1000);
  }, []);

  const handleSendCode = async () => {
    setError("");
    setNotice("");
    if (!email.trim()) {
      setError(t("emailRequired"));
      return;
    }
    if (!EMAIL_RE.test(email.trim())) {
      setError(t("emailInvalid"));
      return;
    }
    setIsSending(true);
    try {
      await forgotPassword({ email: email.trim() });
      setNotice(t("codeSent")); // 防枚举: 不论邮箱是否存在都提示已发送
      startCountdown();
    } catch (e) {
      setError(toUserMessage(e, t("networkError"), t("errorTraceLabel")));
    } finally {
      setIsSending(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    if (!email.trim() || !EMAIL_RE.test(email.trim())) {
      setError(t("emailInvalid"));
      return;
    }
    if (!/^\d{6}$/.test(code.trim())) {
      setError(t("codeInvalid"));
      return;
    }
    if (!newPassword.trim()) {
      setError(t("passwordRequired"));
      return;
    }
    if (newPassword.length < 6) {
      setError(t("passwordTooShort"));
      return;
    }
    if (newPassword !== confirmPassword) {
      setError(t("passwordMismatch"));
      return;
    }

    setIsSubmitting(true);
    try {
      await resetPassword({ email: email.trim(), code: code.trim(), newPassword });
      onSuccess();
    } catch (e) {
      setError(toUserMessage(e, t("networkError"), t("errorTraceLabel")));
    } finally {
      setIsSubmitting(false);
    }
  };

  const inputClass =
    "w-full pl-10 pr-4 py-3 rounded-lg bg-gray-50 dark:bg-gray-700 " +
    "border border-gray-200 dark:border-gray-600 text-gray-800 dark:text-gray-100 " +
    "placeholder:text-gray-400 dark:placeholder:text-gray-500 " +
    "focus:outline-none focus:ring-2 focus:ring-purple-500/50 focus:border-purple-500 transition-colors";

  return (
    <>
      <h2 className="text-2xl font-bold text-center mb-2 text-gray-800 dark:text-gray-100">
        {t("resetTitle")}
      </h2>
      <p className="text-sm text-center text-gray-500 dark:text-gray-400 mb-6">
        {t("resetSubtitle")}
      </p>

      <form onSubmit={handleSubmit} className="space-y-4">
        {/* 邮箱 */}
        <div className="relative">
          <Mail className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder={t("email")}
            className={inputClass}
            disabled={isSubmitting}
          />
        </div>

        {/* 验证码 + 发送 */}
        <div className="flex gap-2">
          <div className="relative flex-1">
            <ShieldCheck className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
            <input
              type="text"
              inputMode="numeric"
              maxLength={6}
              value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
              placeholder={t("verifyCode")}
              className={inputClass}
              disabled={isSubmitting}
            />
          </div>
          <button
            type="button"
            onClick={handleSendCode}
            disabled={isSending || countdown > 0 || isSubmitting}
            className="shrink-0 px-4 rounded-lg text-sm font-medium whitespace-nowrap
                       border border-purple-500 text-purple-600 dark:text-purple-400
                       hover:bg-purple-50 dark:hover:bg-purple-900/30
                       disabled:opacity-50 disabled:cursor-not-allowed transition-colors
                       flex items-center justify-center gap-1"
          >
            {isSending ? (
              <Loader2 className="w-4 h-4 animate-spin" />
            ) : countdown > 0 ? (
              t("resendCode", { seconds: countdown })
            ) : (
              t("sendCode")
            )}
          </button>
        </div>

        {/* 新密码 */}
        <div className="relative">
          <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
          <input
            type="password"
            value={newPassword}
            onChange={(e) => setNewPassword(e.target.value)}
            placeholder={t("newPassword")}
            className={inputClass}
            disabled={isSubmitting}
          />
        </div>

        {/* 确认新密码 */}
        <div className="relative">
          <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
          <input
            type="password"
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            placeholder={t("confirmNewPassword")}
            className={inputClass}
            disabled={isSubmitting}
          />
        </div>

        {notice && (
          <div className="p-3 rounded-lg bg-green-50 dark:bg-green-900/20 text-green-600 dark:text-green-400 text-sm text-center">
            {notice}
          </div>
        )}
        {error && (
          <div className="p-3 rounded-lg bg-red-50 dark:bg-red-900/20 text-red-600 dark:text-red-400 text-sm text-center">
            {error}
          </div>
        )}

        <button
          type="submit"
          disabled={isSubmitting}
          className="w-full py-3 rounded-lg font-medium text-white
                     bg-gradient-to-r from-purple-500 to-red-500
                     hover:from-purple-600 hover:to-red-600
                     disabled:opacity-50 disabled:cursor-not-allowed
                     transition-all duration-200 flex items-center justify-center gap-2"
        >
          {isSubmitting ? (
            <>
              <Loader2 className="w-5 h-5 animate-spin" />
              {t("resetting")}
            </>
          ) : (
            t("resetButton")
          )}
        </button>
      </form>

      <div className="mt-6 text-center">
        <button
          onClick={onBack}
          className="inline-flex items-center gap-1 text-sm text-gray-500 dark:text-gray-400 hover:text-purple-500"
        >
          <ArrowLeft className="w-4 h-4" />
          {t("backToLogin")}
        </button>
      </div>
    </>
  );
}

export default ForgotPasswordForm;
