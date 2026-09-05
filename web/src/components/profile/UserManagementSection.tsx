"use client";

/**
 * 人员管理区块 (admin only, role>=3)。
 * 嵌在 /profile 页底部, role<3 的用户不渲染 (页面侧 useHasRole 守门)。
 *
 * 交互: 表格行内 role 下拉 + status 封禁/解封按钮, 改了即时 PUT (无需点保存)。
 * 数据源: getAdminUsers (网关 /api/admin/users), 分页。
 */
import { useState, useEffect, useCallback } from "react";
import { Users, Ban, CheckCircle2, ChevronLeft, ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { useAuthStore } from "@/store/authStore";
import {
  getAdminUsers,
  grantUserPermission,
  revokeUserPermission,
  updateUserStatus,
  Permission,
  UserStatus,
  type AdminUser,
} from "@/api/admin";
import { LoadingSpinner } from "@/components/ui";

/**
 * 可勾选的权限。
 *
 * ⛔ 刻意【不含 `*`】—— 超级管理员不应该从这个界面授予。
 * 它能匹配一切(包括将来新增的权限), 而"点一下复选框"这个交互的分量
 * 与那个后果不相称。需要授 `*` 请走 DB 或另开一条有二次确认的路径。
 */
const PERMISSION_OPTIONS: { value: string; label: string }[] = [
  { value: Permission.ContentAdult, label: "成人内容" },
  { value: Permission.ContentManage, label: "内容管理" },
  { value: Permission.UserManage, label: "人员管理" },
];

const PAGE_SIZE = 20;

export function UserManagementSection() {
  const t = useTranslations("userManagement");
  const currentUser = useAuthStore((s) => s.user);

  const [users, setUsers] = useState<AdminUser[]>([]);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(0);
  const [page, setPage] = useState(1);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async (p: number) => {
    setIsLoading(true);
    setError(null);
    try {
      const res = await getAdminUsers({ page: p, pageSize: PAGE_SIZE });
      setUsers(res.list ?? []);
      setTotal(res.total ?? 0);
      setTotalPages(res.totalPages ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("loadFailed"));
    } finally {
      setIsLoading(false);
    }
  }, [t]);

  useEffect(() => {
    load(page);
  }, [page, load]);

  const flashNotice = (msg: string) => {
    setNotice(msg);
    setTimeout(() => setNotice(null), 2500);
  };

  // 本地乐观更新单行 (避免整页 reload 闪烁)
  const patchUser = (id: string, patch: Partial<AdminUser>) => {
    setUsers((prev) => prev.map((u) => (u.id === id ? { ...u, ...patch } : u)));
  };

  /**
   * 切换一条权限。
   *
   * ⚠️ 与旧的"改角色档位"不同: 权限是【多选】而不是单选 ——
   * 旧模型里选 VIP 就自动失去了普通用户以外的一切, 因为它是一个数字;
   * 新模型里每一条独立授予/撤销, 所以这里是 toggle 而不是 select。
   *
   * ⭐ 撤销【立即生效】—— 权限不在 token 里, 目标用户无需重新登录。
   */
  const handlePermissionToggle = useCallback(
    async (u: AdminUser, permission: string, next: boolean) => {
      const prev = u.permissions ?? [];
      const optimistic = next
        ? [...prev, permission]
        : prev.filter((p) => p !== permission);
      setBusyId(u.id);
      setError(null);
      patchUser(u.id, { permissions: optimistic }); // 乐观
      try {
        if (next) {
          await grantUserPermission(u.id, permission);
        } else {
          await revokeUserPermission(u.id, permission);
        }
        flashNotice(t("roleUpdateSuccess"));
      } catch (err) {
        patchUser(u.id, { permissions: prev }); // 回滚
        setError(err instanceof Error ? err.message : t("updateFailed"));
      } finally {
        setBusyId(null);
      }
    },
    [t]
  );

  const handleStatusToggle = useCallback(
    async (u: AdminUser) => {
      const next = u.status === UserStatus.Banned ? UserStatus.Active : UserStatus.Banned;
      const prevStatus = u.status;
      setBusyId(u.id);
      setError(null);
      patchUser(u.id, { status: next }); // 乐观
      try {
        await updateUserStatus(u.id, next);
        flashNotice(t("statusUpdateSuccess"));
      } catch (err) {
        patchUser(u.id, { status: prevStatus }); // 回滚
        setError(err instanceof Error ? err.message : t("updateFailed"));
      } finally {
        setBusyId(null);
      }
    },
    [t]
  );

  /**
   * 是否为第三方账号。
   *
   * 空值当作密码账号：存量用户是在 auth_type 列存在之前建的。
   * 这个方向的误判是安全的 —— 把密码账号错标成第三方，会让管理员以为它没有密码。
   */
  const isFederated = (u: AdminUser): boolean => u.authType === "federated";

  const statusLabel = (status: string): string => {
    switch (status) {
      case UserStatus.Active:
        return t("statusActive");
      case UserStatus.Inactive:
        return t("statusInactive");
      case UserStatus.Banned:
        return t("statusBanned");
      default:
        return status;
    }
  };

  const statusBadgeClass = (status: string): string => {
    switch (status) {
      case UserStatus.Active:
        return "bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300";
      case UserStatus.Banned:
        return "bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300";
      default:
        return "bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-300";
    }
  };

  const formatDate = (s?: string | null): string => {
    if (!s) return "-";
    try {
      return new Date(s).toLocaleString();
    } catch {
      return s;
    }
  };

  return (
    <div className="bg-white dark:bg-gray-800 rounded-2xl shadow-lg overflow-hidden">
      {/* header */}
      <div className="bg-gradient-to-r from-amber-500 to-orange-500 p-6">
        <div className="flex items-center gap-3 text-white">
          <Users className="w-6 h-6" />
          <div>
            <h2 className="text-xl font-bold">{t("title")}</h2>
            <p className="text-white/80 text-sm">{t("subtitle")}</p>
          </div>
        </div>
      </div>

      <div className="p-6">
        {notice && (
          <div className="mb-4 p-3 rounded-lg bg-green-100 dark:bg-green-900/30 text-green-700 dark:text-green-300 text-sm">
            {notice}
          </div>
        )}
        {error && (
          <div className="mb-4 p-3 rounded-lg bg-red-100 dark:bg-red-900/30 text-red-700 dark:text-red-300 text-sm">
            {error}
          </div>
        )}

        <p className="mb-4 text-sm text-gray-500 dark:text-gray-400">
          {t("total", { count: total })}
        </p>

        {isLoading ? (
          <div className="flex items-center justify-center py-12">
            <LoadingSpinner size="lg" />
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-gray-500 dark:text-gray-400 border-b border-gray-200 dark:border-gray-700">
                  <th className="py-3 px-2 font-medium">{t("colUser")}</th>
                  <th className="py-3 px-2 font-medium">{t("colEmail")}</th>
                  <th className="py-3 px-2 font-medium">{t("colRole")}</th>
                  <th className="py-3 px-2 font-medium">{t("colStatus")}</th>
                  <th className="py-3 px-2 font-medium">{t("colLastLogin")}</th>
                  <th className="py-3 px-2 font-medium text-right">{t("colAction")}</th>
                </tr>
              </thead>
              <tbody>
                {users.map((u) => {
                  const isSelf = currentUser?.userID === u.id;
                  const isBusy = busyId === u.id;
                  return (
                    <tr
                      key={u.id}
                      className="border-b border-gray-100 dark:border-gray-700/50 hover:bg-gray-50 dark:hover:bg-gray-700/30"
                    >
                      {/* 用户 */}
                      <td className="py-3 px-2">
                        <div className="flex items-center gap-2">
                          <div className="w-8 h-8 rounded-full bg-gradient-to-br from-blue-500 to-purple-500 flex items-center justify-center text-white text-xs font-bold shrink-0">
                            {(u.name || u.username).charAt(0).toUpperCase()}
                          </div>
                          <div className="min-w-0">
                            <p className="text-gray-800 dark:text-gray-200 truncate">
                              {u.name || u.username}
                              {isSelf && (
                                <span className="ml-1 text-xs text-amber-600 dark:text-amber-400">
                                  {t("self")}
                                </span>
                              )}
                            </p>
                            <div className="flex items-center gap-1.5">
                              <p className="text-xs text-gray-400 truncate">@{u.username}</p>
                              {isFederated(u) && (
                                <span
                                  className="shrink-0 rounded px-1.5 py-px text-[10px] font-medium text-violet-600 ring-1 ring-violet-300 dark:text-violet-300 dark:ring-violet-500/40"
                                  title="第三方账号（Akasha 登录），没有密码"
                                >
                                  Akasha
                                </span>
                              )}
                            </div>
                          </div>
                        </div>
                      </td>
                      {/* 邮箱 */}
                      <td className="py-3 px-2 text-gray-600 dark:text-gray-300">
                        {/*
                          两列邮箱语义不同，不能混为一谈：
                            email          用户向 geass 证明过的（注册时验过码）—— 找回密码的依据
                            upstreamEmail  上游 IdP 声称的 —— 仅供参考，不可用于任何认证决策
                          所以后者显示时明确标注来源，避免管理员误以为它同样可信。
                        */}
                        {u.email ? (
                          u.email
                        ) : u.upstreamEmail ? (
                          <span className="text-gray-500 dark:text-gray-400">
                            {u.upstreamEmail}
                            <span className="ml-1 text-[10px] text-gray-400">（上游）</span>
                          </span>
                        ) : (
                          "-"
                        )}
                      </td>
                      {/* 权限勾选 —— ⚠️ 多选而非单选: 权限互相独立, 不是档位 */}
                      <td className="py-3 px-2">
                        <div className="flex flex-col gap-1">
                          {PERMISSION_OPTIONS.map((opt) => {
                            const checked = (u.permissions ?? []).includes(opt.value);
                            return (
                              <label
                                key={opt.value}
                                className="flex items-center gap-1.5 text-xs whitespace-nowrap"
                                title={isSelf ? t("selfRoleLocked") : opt.value}
                              >
                                <input
                                  type="checkbox"
                                  checked={checked}
                                  disabled={isBusy || isSelf}
                                  onChange={(e) => handlePermissionToggle(u, opt.value, e.target.checked)}
                                  className="rounded disabled:opacity-50 disabled:cursor-not-allowed"
                                />
                                <span className="text-gray-700 dark:text-gray-300">{opt.label}</span>
                              </label>
                            );
                          })}
                          {/* ⭐ 一条都没有是正常状态, 显式提示以免看起来像"没加载出来" */}
                          {(u.permissions ?? []).length === 0 && (
                            <span className="text-[10px] text-gray-400">（无权限 · 正常）</span>
                          )}
                        </div>
                      </td>
                      {/* 状态徽章 */}
                      <td className="py-3 px-2">
                        <span
                          className={`inline-block px-2 py-0.5 rounded-full text-xs ${statusBadgeClass(u.status)}`}
                        >
                          {statusLabel(u.status)}
                        </span>
                      </td>
                      {/* 最后登录 */}
                      <td className="py-3 px-2 text-gray-500 dark:text-gray-400 whitespace-nowrap">
                        {formatDate(u.lastLoginAt)}
                      </td>
                      {/* 操作: 封禁/解封 */}
                      <td className="py-3 px-2 text-right">
                        {isSelf ? (
                          <span className="text-xs text-gray-400">-</span>
                        ) : u.status === UserStatus.Banned ? (
                          <button
                            onClick={() => handleStatusToggle(u)}
                            disabled={isBusy}
                            className="inline-flex items-center gap-1 px-3 py-1 rounded-md text-green-600 dark:text-green-400 hover:bg-green-50 dark:hover:bg-green-900/30 disabled:opacity-50 transition-colors"
                          >
                            <CheckCircle2 className="w-4 h-4" />
                            {t("unban")}
                          </button>
                        ) : (
                          <button
                            onClick={() => handleStatusToggle(u)}
                            disabled={isBusy}
                            className="inline-flex items-center gap-1 px-3 py-1 rounded-md text-red-600 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-900/30 disabled:opacity-50 transition-colors"
                          >
                            <Ban className="w-4 h-4" />
                            {t("ban")}
                          </button>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>

            {/* 分页 */}
            {totalPages > 1 && (
              <div className="flex items-center justify-center gap-4 mt-6">
                <button
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                  disabled={page <= 1}
                  className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-600 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-700 disabled:opacity-40 disabled:cursor-not-allowed"
                >
                  <ChevronLeft className="w-4 h-4" />
                  {t("prev")}
                </button>
                <span className="text-sm text-gray-500 dark:text-gray-400">
                  {page} / {totalPages}
                </span>
                <button
                  onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                  disabled={page >= totalPages}
                  className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-600 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-700 disabled:opacity-40 disabled:cursor-not-allowed"
                >
                  {t("next")}
                  <ChevronRight className="w-4 h-4" />
                </button>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
