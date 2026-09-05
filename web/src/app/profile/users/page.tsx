"use client";

/**
 * 人员管理独立页 (/profile/users)。admin only (role>=3)。
 * 非 admin / 未登录 → 重定向回个人中心。后端网关 RESTAdminPrefixes + requireAdmin 仍是真正的门禁。
 */
import { useEffect } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { useTranslations } from "next-intl";
import { useAuthStore , useHasPermission } from "@/store/authStore";
import { UserManagementSection } from "@/components/profile/UserManagementSection";
import { LoadingSpinner } from "@/components/ui";

const PERM_USER_MANAGE = "user:manage";

export default function UserManagementPage() {
  const router = useRouter();
  const t = useTranslations("userManagement");
  const { user, isAuthenticated, isLoading: authLoading } = useAuthStore();
  const hasUserManage = useHasPermission(PERM_USER_MANAGE);

  // 未登录 / 非 admin → 回个人中心
  useEffect(() => {
    if (authLoading) return;
    if (!isAuthenticated || !user || !hasUserManage) {
      router.replace("/profile");
    }
  }, [authLoading, isAuthenticated, user, hasUserManage, router]);

  if (authLoading || !isAuthenticated || !user || !hasUserManage) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <LoadingSpinner size="lg" />
      </div>
    );
  }

  return (
    <div className="max-w-5xl mx-auto px-4 py-8">
      <Link
        href="/profile"
        className="inline-flex items-center gap-1 mb-6 text-sm text-gray-500 dark:text-gray-400 hover:text-gray-700 dark:hover:text-gray-200 transition-colors"
      >
        <ArrowLeft className="w-4 h-4" />
        {t("backToProfile")}
      </Link>

      <UserManagementSection />
    </div>
  );
}
