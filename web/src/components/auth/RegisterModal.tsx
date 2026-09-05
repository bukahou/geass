"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { toUserMessage } from "@/api/core/error";
import { X, User, Lock, Mail, IdCard, ShieldCheck, Loader2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { register as registerApi, sendRegisterCode } from "@/api/auth";

interface RegisterModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSwitchToLogin?: () => void;
  onSuccess?: () => void;
}

const RESEND_SECONDS = 60;
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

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
  const [nickname, setNickname] = useState("");
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");

  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [isLoading, setIsLoading] = useState(false); // 注册提交中
  const [isSending, setIsSending] = useState(false); // 发码中
  const [countdown, setCountdown] = useState(0); // 重发倒计时

  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const resetForm = useCallback(() => {
    setUsername("");
    setPassword("");
    setConfirmPassword("");
    setNickname("");
    setEmail("");
    setCode("");
    setError("");
    setNotice("");
    setCountdown(0);
    if (timerRef.current) clearInterval(timerRef.current);
  }, []);

  // ESC 关闭
  useEffect(() => {
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === "Escape" && isOpen) onClose();
    };
    window.addEventListener("keydown", handleEsc);
    return () => window.removeEventListener("keydown", handleEsc);
  }, [isOpen, onClose]);

  // 关闭时重置
  useEffect(() => {
    if (!isOpen) resetForm();
  }, [isOpen, resetForm]);

  // 卸载清倒计时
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

  // 校验四字段 (发码 + 注册都先过这关)
  const validateFields = (): string | null => {
    if (!username.trim()) return t("usernameRequired");
    if (username.length < 3) return t("usernameTooShort");
    if (!password.trim()) return t("passwordRequired");
    if (password.length < 6) return t("passwordTooShort");
    if (password !== confirmPassword) return t("passwordMismatch");
    if (!nickname.trim()) return t("nicknameRequired");
    if (!email.trim()) return t("emailRequired");
    if (!EMAIL_RE.test(email.trim())) return t("emailInvalid");
    return null;
  };

  // 发送验证码
  const handleSendCode = async () => {
    setError("");
    setNotice("");
    const invalid = validateFields();
    if (invalid) {
      setError(invalid);
      return;
    }
    setIsSending(true);
    try {
      await sendRegisterCode({ username: username.trim(), email: email.trim() });
      setNotice(t("codeSent"));
      startCountdown();
    } catch (e) {
      setError(toUserMessage(e, t("networkError"), t("errorTraceLabel")));
    } finally {
      setIsSending(false);
    }
  };

  // 注册
  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    const invalid = validateFields();
    if (invalid) {
      setError(invalid);
      return;
    }
    if (!code.trim()) {
      setError(t("codeRequired"));
      return;
    }
    if (!/^\d{6}$/.test(code.trim())) {
      setError(t("codeInvalid"));
      return;
    }

    setIsLoading(true);
    try {
      const r = await registerApi({
        username: username.trim(),
        password,
        nickname: nickname.trim(),
        email: email.trim(),
        code: code.trim(),
      });
      onSuccess?.();
      if (r.passwordBreached) {
        // ⚠️ 注册已成功 (后端是警告放行)。留在本页把警告说清楚, 由用户自己点"去登录"。
        setNotice(t("passwordBreachedWarning", { count: r.breachCount ?? 0 }));
      } else {
        onSwitchToLogin?.();
      }
    } catch (e) {
      setError(toUserMessage(e, t("networkError"), t("errorTraceLabel")));
    } finally {
      setIsLoading(false);
    }
  };

  if (!isOpen) return null;

  const inputClass =
    "w-full pl-10 pr-4 py-3 rounded-lg bg-gray-50 dark:bg-gray-700 " +
    "border border-gray-200 dark:border-gray-600 text-gray-800 dark:text-gray-100 " +
    "placeholder:text-gray-400 dark:placeholder:text-gray-500 " +
    "focus:outline-none focus:ring-2 focus:ring-purple-500/50 focus:border-purple-500 transition-colors";

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center">
      <div className="absolute inset-0 bg-black/50 backdrop-blur-sm" onClick={onClose} />

      <div
        className="relative w-full max-w-md mx-4 bg-white dark:bg-gray-800
                   rounded-2xl shadow-2xl overflow-hidden
                   animate-in fade-in zoom-in-95 duration-200"
      >
        <div className="h-2 bg-gradient-to-r from-purple-500 to-red-500" />

        <button
          onClick={onClose}
          className="absolute top-4 right-4 p-2 rounded-full text-gray-400
                     hover:text-gray-600 dark:hover:text-gray-300
                     hover:bg-gray-100 dark:hover:bg-gray-700 transition-colors"
        >
          <X className="w-5 h-5" />
        </button>

        <div className="p-8">
          <h2 className="text-2xl font-bold text-center mb-2 text-gray-800 dark:text-gray-100">
            {t("register")}
          </h2>
          <p className="text-sm text-center text-gray-500 dark:text-gray-400 mb-6">
            {t("createAccount")}
          </p>

          <form onSubmit={handleSubmit} className="space-y-4">
            {/* 用户名 */}
            <div className="relative">
              <User className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
              <input
                type="text"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder={t("username")}
                className={inputClass}
                disabled={isLoading}
              />
            </div>

            {/* 密码 */}
            <div className="relative">
              <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={t("password")}
                className={inputClass}
                disabled={isLoading}
              />
            </div>

            {/* 确认密码 */}
            <div className="relative">
              <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
              <input
                type="password"
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                placeholder={t("confirmPassword")}
                className={inputClass}
                disabled={isLoading}
              />
            </div>

            {/* 昵称 */}
            <div className="relative">
              <IdCard className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
              <input
                type="text"
                value={nickname}
                onChange={(e) => setNickname(e.target.value)}
                placeholder={t("nickname")}
                className={inputClass}
                disabled={isLoading}
              />
            </div>

            {/* 邮箱 */}
            <div className="relative">
              <Mail className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder={t("email")}
                className={inputClass}
                disabled={isLoading}
              />
            </div>

            {/* 验证码 + 发送按钮 */}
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
                  disabled={isLoading}
                />
              </div>
              <button
                type="button"
                onClick={handleSendCode}
                disabled={isSending || countdown > 0 || isLoading}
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

            {/* 成功/错误提示 */}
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

            {/* 注册按钮 */}
            <button
              type="submit"
              disabled={isLoading}
              className="w-full py-3 rounded-lg font-medium text-white
                         bg-gradient-to-r from-purple-500 to-red-500
                         hover:from-purple-600 hover:to-red-600
                         disabled:opacity-50 disabled:cursor-not-allowed
                         transition-all duration-200 flex items-center justify-center gap-2"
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
