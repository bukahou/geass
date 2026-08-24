/**
 * ========================================
 * Admin 人员管理 API (geass-go BFF)
 * ========================================
 * 走网关 /api/admin/users* (仅 admin role>=3 可访问, 网关门禁 + 下游 requireAdmin 双重拦截)。
 * 底层调 orval 生成的 listUsers / updateUserRole / updateUserStatus。
 *
 * AdminUser DTO 已是干净结构 (不含 password), 无需像 tag.ts 那样做兼容映射, 直接透出。
 */
import {
  queryUsers,
  updateUserRole as genUpdateUserRole,
  updateUserStatus as genUpdateUserStatus,
} from "@/api/generated/admin/admin";
import type {AdminUser, AdminUserPage} from "@/api/generated/model";

export type { AdminUser, AdminUserPage };

/** 用户权限档位 (跟后端 model.Role* + 网关 RESTMinRole 对齐)。 */
export const UserRole = {
  Normal: 1, // 普通
  VIP: 2, // VIP, 解锁成人内容
  Admin: 3, // 管理员
} as const;

/** 用户状态 (跟 DB enum + 后端 model.Status* 对齐)。 */
export const UserStatus = {
  Active: "active",
  Inactive: "inactive",
  Banned: "banned",
} as const;
export type UserStatusValue = (typeof UserStatus)[keyof typeof UserStatus];

/** 分页列出所有用户 (无密码)。statusFilter 留空=全部。 */
/** 旧 ListUsersParams 随 /api-old 删除而消失, 形状与新 body 相同 */
export interface AdminUsersQuery {
  status?: string;
  page?: number;
  pageSize?: number;
}

export async function getAdminUsers(params?: AdminUsersQuery): Promise<AdminUserPage> {
  return queryUsers(params);
}

/** 调整用户权限档位 (1=普通 / 2=VIP / 3=管理员)。 */
export async function updateUserRole(id: number, role: number): Promise<void> {
  await genUpdateUserRole(id, { role });
}

/** 封禁 / 开启用户 (active / inactive / banned)。 */
export async function updateUserStatus(id: number, status: string): Promise<void> {
  await genUpdateUserStatus(id, { status });
}
