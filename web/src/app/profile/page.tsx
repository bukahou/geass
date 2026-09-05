"use client";

import { useState, useEffect, useCallback } from "react";
import { useRouter } from "next/navigation";
import { User, Mail, Calendar, Shield, Edit2, Lock, Save, X, Users, ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import Link from "next/link";
import { useAuthStore , useHasPermission } from "@/store/authStore";
import { ProfileStatsRow } from "@/components/home/ProfileStatsRow";
import { updateUserInfo, updatePassword, getUserInfo, requestEmailChange, confirmEmailChange } from "@/api/auth";
import { LoadingSpinner } from "@/components/ui";

const PERM_USER_MANAGE = "user:manage";

type EditMode = "none" | "profile" | "password" | "email";

export default function ProfilePage() {
  const router = useRouter();
  const t = useTranslations("profile");
  const tCommon = useTranslations("common");
  const tAdmin = useTranslations("userManagement");

  const { user, isAuthenticated, isLoading: authLoading, updateUser } = useAuthStore();
  const hasUserManage = useHasPermission(PERM_USER_MANAGE);

  const [editMode, setEditMode] = useState<EditMode>("none");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);

  // Profile edit form
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");

  // Password edit form
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");

  // ⭐ 改邮箱 (批次四 ⑩): 新地址 → 发码 → 输码 → 确认。⛔ 邮箱不再能从资料表单直接改 (会 412)。
  const [newEmail, setNewEmail] = useState("");
  const [emailCode, setEmailCode] = useState("");
  const [emailCodeSent, setEmailCodeSent] = useState(false);

  // Initialize form values when user data is available
  useEffect(() => {
    if (user) {
      setName(user.name || "");
      setEmail(user.email || "");
    }
  }, [user]);

  // Redirect if not authenticated
  useEffect(() => {
    if (!authLoading && !isAuthenticated) {
      router.push("/");
    }
  }, [authLoading, isAuthenticated, router]);

  // 权限的显示名。
  //
  // ⚠️ 权限【不是档位】—— 互相独立, 可以同时有多条也可以一条都没有。
  // ⭐ 一条都没有是【正常状态】而不是"最低档": 收藏/历史只要求有账号。
  // ⛔ 所以这里没有"普通用户"这个条目, 那是旧 role 模型的概念。
  const permNames: Record<string, string> = {
    "*": t("roleAdmin"),
    "user:manage": t("roleAdmin"),
    "content:adult": t("roleVip"),
  };
  const describePermissions = (perms: string[]): string =>
    perms.length ? perms.map((p) => permNames[p] ?? p).join(" · ") : "—";


  // Format registration date
  const formatDate = (dateStr?: string): string => {
    if (!dateStr) return "-";
    try {
      return new Date(dateStr).toLocaleDateString();
    } catch {
      return dateStr;
    }
  };

  // Cancel editing
  const handleCancel = useCallback(() => {
    setEditMode("none");
    setError(null);
    setSuccess(null);
    // Reset form values
    if (user) {
      setName(user.name || "");
      setEmail(user.email || "");
    }
    setOldPassword("");
    setNewPassword("");
    setConfirmPassword("");
    setNewEmail("");
    setEmailCode("");
    setEmailCodeSent(false);
  }, [user]);

  // Save profile changes
  const handleSaveProfile = useCallback(async () => {
    if (!name.trim()) {
      setError(t("nicknameRequired"));
      return;
    }

    setIsSubmitting(true);
    setError(null);

    try {
      const updated = await updateUserInfo({ name: name.trim(), email: email.trim() });
      // 成功 (失败会抛错); 用返回的用户更新本地状态
      updateUser({ name: updated.name, email: updated.email });
      setSuccess(t("updateSuccess"));
      setEditMode("none");
      setTimeout(() => setSuccess(null), 3000);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("updateFailed"));
    } finally {
      setIsSubmitting(false);
    }
  }, [name, email, updateUser, t]);

  // Save password changes
  const handleSavePassword = useCallback(async () => {
    if (!oldPassword || !newPassword) {
      setError(t("passwordRequired"));
      return;
    }
    if (newPassword !== confirmPassword) {
      setError(t("passwordMismatch"));
      return;
    }
    if (newPassword.length < 6) {
      setError(t("passwordTooShort"));
      return;
    }

    setIsSubmitting(true);
    setError(null);

    try {
      const advice = await updatePassword({ oldPassword, newPassword });
      // 成功 (失败会抛错)。⚠️ 命中泄露库也已改成功 —— 后端是警告放行, 这里只是提示。
      setSuccess(
        advice.passwordBreached
          ? t("passwordSuccessBreached", { count: advice.breachCount ?? 0 })
          : t("passwordSuccess"),
      );
      setEditMode("none");
      setOldPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setTimeout(() => setSuccess(null), 3000);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("passwordFailed"));
    } finally {
      setIsSubmitting(false);
    }
  }, [oldPassword, newPassword, confirmPassword, t]);

  // 改邮箱: 第一步发码 (不改库)
  const handleSendEmailCode = useCallback(async () => {
    const addr = newEmail.trim();
    if (!addr || !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(addr)) {
      setError(t("emailInvalid"));
      return;
    }
    setIsSubmitting(true);
    setError(null);
    try {
      await requestEmailChange(addr);
      // ⚠️ 后端对"新地址已被占用"也返回成功 (防枚举), 所以这里只能说"若地址可用则已发码"
      setEmailCodeSent(true);
      setSuccess(t("emailCodeSent"));
      setTimeout(() => setSuccess(null), 3000);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("emailChangeFailed"));
    } finally {
      setIsSubmitting(false);
    }
  }, [newEmail, t]);

  // 改邮箱: 第二步验码。成功后后端已吊销全部会话并重签当前设备 (token 已由 api 层写回)。
  const handleConfirmEmail = useCallback(async () => {
    if (!emailCode.trim()) {
      setError(t("codeRequired"));
      return;
    }
    setIsSubmitting(true);
    setError(null);
    try {
      const r = await confirmEmailChange(emailCode.trim());
      updateUser({ email: r.newEmail });
      setEmail(r.newEmail);
      setSuccess(t("emailChanged"));
      setEditMode("none");
      setNewEmail("");
      setEmailCode("");
      setEmailCodeSent(false);
      setTimeout(() => setSuccess(null), 3000);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("emailChangeFailed"));
    } finally {
      setIsSubmitting(false);
    }
  }, [emailCode, updateUser, t]);

  if (authLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <LoadingSpinner size="lg" />
      </div>
    );
  }

  if (!isAuthenticated || !user) {
    return null;
  }

  return (
    <div className="max-w-3xl mx-auto px-4 py-8">
      {/* Page header */}
      <div className="flex items-center gap-3 mb-8">
        <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-blue-500 to-purple-500 flex items-center justify-center">
          <User className="w-6 h-6 text-white" />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-200">
            {t("title")}
          </h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {t("subtitle")}
          </p>
        </div>
      </div>

      {/* Success/Error messages */}
      {success && (
        <div className="mb-6 p-4 rounded-lg bg-green-100 dark:bg-green-900/30 text-green-700 dark:text-green-300">
          {success}
        </div>
      )}
      {error && (
        <div className="mb-6 p-4 rounded-lg bg-red-100 dark:bg-red-900/30 text-red-700 dark:text-red-300">
          {error}
        </div>
      )}

      {/* Profile card */}
      <div className="bg-white dark:bg-gray-800 rounded-2xl shadow-lg overflow-hidden">
        {/* Avatar section (iOS profile-banner 素材做背景) */}
        <div
          className="relative p-6 bg-cover bg-center"
          style={{ backgroundImage: "url(/banners/profile-banner.webp)" }}
        >
          <div className="absolute inset-0 bg-gradient-to-r from-black/60 to-black/20" />
          <div className="relative flex items-center gap-4">
            <div className="w-20 h-20 rounded-full bg-white/20 backdrop-blur-sm flex items-center justify-center text-white text-3xl font-bold">
              {user.name?.charAt(0).toUpperCase() || user.username?.charAt(0).toUpperCase() || "U"}
            </div>
            <div className="text-white">
              <h2 className="text-xl font-bold">{user.name || user.username}</h2>
              <p className="text-white/80">@{user.username}</p>
            </div>
          </div>
        </div>

        {/* Info section */}
        <div className="p-6 space-y-6">
          {/* 统计: 收藏 / 历史 总数 */}
          <ProfileStatsRow />

          {/* Basic info */}
          <div>
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
                {t("basicInfo")}
              </h3>
              {editMode === "none" && (
                <button
                  onClick={() => setEditMode("profile")}
                  className="flex items-center gap-1 px-3 py-1.5 text-sm text-blue-600 dark:text-blue-400 hover:bg-blue-50 dark:hover:bg-blue-900/30 rounded-lg transition-colors"
                >
                  <Edit2 className="w-4 h-4" />
                  {t("editProfile")}
                </button>
              )}
            </div>

            {editMode === "profile" ? (
              // Edit mode
              <div className="space-y-4">
                <div>
                  <label className="block text-sm font-medium text-gray-600 dark:text-gray-400 mb-1">
                    {t("nickname")}
                  </label>
                  <input
                    type="text"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    className="w-full px-4 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-200 focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                    placeholder={t("nickname")}
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-gray-600 dark:text-gray-400 mb-1">
                    {t("email")}
                  </label>
                  {/* ⛔ 邮箱不能从这里改: 直接写入会绕过验证 (后端返回 412)。走下方「修改邮箱」流程。 */}
                  <input
                    type="email"
                    value={email}
                    readOnly
                    className="w-full px-4 py-2 border border-gray-200 dark:border-gray-700 rounded-lg bg-gray-100 dark:bg-gray-800 text-gray-500 dark:text-gray-400 cursor-not-allowed"
                    placeholder={t("email")}
                  />
                  <p className="mt-1 text-xs text-gray-500 dark:text-gray-400">{t("emailReadonlyHint")}</p>
                </div>
                <div className="flex gap-2">
                  <button
                    onClick={handleSaveProfile}
                    disabled={isSubmitting}
                    className="flex items-center gap-1 px-4 py-2 bg-blue-600 hover:bg-blue-700 text-white rounded-lg transition-colors disabled:opacity-50"
                  >
                    {isSubmitting ? (
                      <LoadingSpinner size="sm" />
                    ) : (
                      <Save className="w-4 h-4" />
                    )}
                    {t("save")}
                  </button>
                  <button
                    onClick={handleCancel}
                    disabled={isSubmitting}
                    className="flex items-center gap-1 px-4 py-2 bg-gray-200 dark:bg-gray-700 hover:bg-gray-300 dark:hover:bg-gray-600 text-gray-700 dark:text-gray-300 rounded-lg transition-colors"
                  >
                    <X className="w-4 h-4" />
                    {t("cancel")}
                  </button>
                </div>
              </div>
            ) : (
              // View mode
              <div className="grid gap-4">
                <div className="flex items-center gap-3 p-3 bg-gray-50 dark:bg-gray-700/50 rounded-lg">
                  <User className="w-5 h-5 text-gray-400" />
                  <div>
                    <p className="text-xs text-gray-500 dark:text-gray-400">{t("username")}</p>
                    <p className="text-gray-800 dark:text-gray-200">{user.username}</p>
                  </div>
                </div>
                <div className="flex items-center gap-3 p-3 bg-gray-50 dark:bg-gray-700/50 rounded-lg">
                  <User className="w-5 h-5 text-gray-400" />
                  <div>
                    <p className="text-xs text-gray-500 dark:text-gray-400">{t("nickname")}</p>
                    <p className="text-gray-800 dark:text-gray-200">{user.name || "-"}</p>
                  </div>
                </div>
                <div className="flex items-center gap-3 p-3 bg-gray-50 dark:bg-gray-700/50 rounded-lg">
                  <Mail className="w-5 h-5 text-gray-400" />
                  <div className="flex-1">
                    <p className="text-xs text-gray-500 dark:text-gray-400">{t("email")}</p>
                    <p className="text-gray-800 dark:text-gray-200">{user.email || "-"}</p>
                  </div>
                  {editMode === "none" && (
                    <button
                      onClick={() => setEditMode("email")}
                      className="px-3 py-1.5 text-sm text-blue-600 dark:text-blue-400 hover:bg-blue-50 dark:hover:bg-blue-900/30 rounded-lg transition-colors"
                    >
                      {t("changeEmail")}
                    </button>
                  )}
                </div>
                {editMode === "email" && (
                  <div className="space-y-3 p-3 border border-blue-200 dark:border-blue-800 rounded-lg">
                    <label className="block text-sm font-medium text-gray-600 dark:text-gray-400">
                      {t("newEmail")}
                    </label>
                    <div className="flex gap-2">
                      <input
                        type="email"
                        value={newEmail}
                        onChange={(e) => setNewEmail(e.target.value)}
                        disabled={emailCodeSent}
                        className="flex-1 px-4 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-200 focus:ring-2 focus:ring-blue-500 focus:border-transparent disabled:opacity-60"
                        placeholder={t("newEmail")}
                      />
                      <button
                        onClick={handleSendEmailCode}
                        disabled={isSubmitting}
                        className="px-4 py-2 bg-blue-600 hover:bg-blue-700 text-white rounded-lg transition-colors disabled:opacity-50"
                      >
                        {emailCodeSent ? t("resendEmailCode") : t("sendEmailCode")}
                      </button>
                    </div>
                    {emailCodeSent && (
                      <div className="flex gap-2">
                        <input
                          type="text"
                          inputMode="numeric"
                          value={emailCode}
                          onChange={(e) => setEmailCode(e.target.value)}
                          className="flex-1 px-4 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-200 focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                          placeholder={t("emailCode")}
                        />
                        <button
                          onClick={handleConfirmEmail}
                          disabled={isSubmitting}
                          className="px-4 py-2 bg-blue-600 hover:bg-blue-700 text-white rounded-lg transition-colors disabled:opacity-50"
                        >
                          {t("confirmEmailChange")}
                        </button>
                      </div>
                    )}
                    <p className="text-xs text-gray-500 dark:text-gray-400">{t("emailChangeHint")}</p>
                    <button onClick={handleCancel} className="text-sm text-gray-500 hover:underline">
                      {t("cancel")}
                    </button>
                  </div>
                )}
                <div className="flex items-center gap-3 p-3 bg-gray-50 dark:bg-gray-700/50 rounded-lg">
                  <Shield className="w-5 h-5 text-gray-400" />
                  <div>
                    <p className="text-xs text-gray-500 dark:text-gray-400">{t("role")}</p>
                    <p className="text-gray-800 dark:text-gray-200">{describePermissions(user.permissions ?? [])}</p>
                  </div>
                </div>
                <div className="flex items-center gap-3 p-3 bg-gray-50 dark:bg-gray-700/50 rounded-lg">
                  <Calendar className="w-5 h-5 text-gray-400" />
                  <div>
                    <p className="text-xs text-gray-500 dark:text-gray-400">{t("registrationDate")}</p>
                    <p className="text-gray-800 dark:text-gray-200">{formatDate(user.registrationDate)}</p>
                  </div>
                </div>
              </div>
            )}
          </div>

          {/* Divider */}
          <hr className="border-gray-200 dark:border-gray-700" />

          {/* Password section */}
          <div>
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
                {t("security")}
              </h3>
              {editMode === "none" && (
                <button
                  onClick={() => setEditMode("password")}
                  className="flex items-center gap-1 px-3 py-1.5 text-sm text-blue-600 dark:text-blue-400 hover:bg-blue-50 dark:hover:bg-blue-900/30 rounded-lg transition-colors"
                >
                  <Lock className="w-4 h-4" />
                  {t("changePassword")}
                </button>
              )}
            </div>

            {editMode === "password" ? (
              <div className="space-y-4">
                <div>
                  <label className="block text-sm font-medium text-gray-600 dark:text-gray-400 mb-1">
                    {t("currentPassword")}
                  </label>
                  <input
                    type="password"
                    value={oldPassword}
                    onChange={(e) => setOldPassword(e.target.value)}
                    className="w-full px-4 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-200 focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                    placeholder={t("currentPassword")}
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-gray-600 dark:text-gray-400 mb-1">
                    {t("newPassword")}
                  </label>
                  <input
                    type="password"
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    className="w-full px-4 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-200 focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                    placeholder={t("newPassword")}
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-gray-600 dark:text-gray-400 mb-1">
                    {t("confirmPassword")}
                  </label>
                  <input
                    type="password"
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    className="w-full px-4 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-800 dark:text-gray-200 focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                    placeholder={t("confirmPassword")}
                  />
                </div>
                <div className="flex gap-2">
                  <button
                    onClick={handleSavePassword}
                    disabled={isSubmitting}
                    className="flex items-center gap-1 px-4 py-2 bg-blue-600 hover:bg-blue-700 text-white rounded-lg transition-colors disabled:opacity-50"
                  >
                    {isSubmitting ? (
                      <LoadingSpinner size="sm" />
                    ) : (
                      <Save className="w-4 h-4" />
                    )}
                    {t("save")}
                  </button>
                  <button
                    onClick={handleCancel}
                    disabled={isSubmitting}
                    className="flex items-center gap-1 px-4 py-2 bg-gray-200 dark:bg-gray-700 hover:bg-gray-300 dark:hover:bg-gray-600 text-gray-700 dark:text-gray-300 rounded-lg transition-colors"
                  >
                    <X className="w-4 h-4" />
                    {t("cancel")}
                  </button>
                </div>
              </div>
            ) : (
              <p className="text-sm text-gray-500 dark:text-gray-400">
                {t("passwordHint")}
              </p>
            )}
          </div>
        </div>
      </div>

      {/* 人员管理入口 —— ⚠️ 这是【渲染判断】不是门禁, 真正的门禁在网关 */}
      {hasUserManage && (
        <Link
          href="/profile/users"
          className="mt-6 flex items-center gap-4 p-5 bg-white dark:bg-gray-800 rounded-2xl shadow-lg hover:shadow-xl transition-shadow group"
        >
          <div className="w-12 h-12 rounded-xl bg-gradient-to-br from-amber-500 to-orange-500 flex items-center justify-center shrink-0">
            <Users className="w-6 h-6 text-white" />
          </div>
          <div className="flex-1 min-w-0">
            <h3 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
              {tAdmin("title")}
            </h3>
            <p className="text-sm text-gray-500 dark:text-gray-400">
              {tAdmin("subtitle")}
            </p>
          </div>
          <ChevronRight className="w-5 h-5 text-gray-400 group-hover:translate-x-1 transition-transform" />
        </Link>
      )}
    </div>
  );
}
