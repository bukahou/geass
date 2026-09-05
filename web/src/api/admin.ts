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
  grantUserPermission as genGrantPermission,
  revokeUserPermission as genRevokePermission,
  updateUserStatus as genUpdateUserStatus,
} from "@/api/generated/admin/admin";
import type {AdminUser, AdminUserPage} from "@/api/generated/model";

export type { AdminUser, AdminUserPage };

/**
 * 可授予的权限 (跟后端 internal/user/model 的常量对齐)。
 *
 * ⚠️ 它们【互相独立】而不是档位阶梯 —— 一个用户可以同时有多条,
 * 也可以一条都没有。⭐ 一条都没有是【正常状态】: 注册买到的是身份不是权力,
 * 收藏与历史只要求有账号。
 *
 * ⚠️ 与旧 role 模型的一处行为差异: 旧的 role>=2 让管理员(3)顺带满足 VIP(2),
 * 新模型里"能管人"与"能看成人内容"是两条独立权限, 需要两者就授两条。
 */
export const Permission = {
  ContentAdult: "content:adult",
  ContentManage: "content:manage",
  UserManage: "user:manage",
  All: "*",
} as const;
export type PermissionValue = (typeof Permission)[keyof typeof Permission];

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

/**
 * 授予一条权限。⭐ 幂等 —— 重复授予不报错。
 *
 * ⛔ 后端只接受白名单内的精确值。传一个拼错的权限会 400 而不是静默存进去 ——
 * 那是刻意的: 存进去的话它永远不命中任何门禁, 而管理员会以为自己授过了。
 */
export async function grantUserPermission(id: string, permission: string): Promise<void> {
  await genGrantPermission(id, { permission });
}

/** 撤销一条权限。⭐ 立即生效 —— 权限不在 token 里, 无需重新登录。 */
export async function revokeUserPermission(id: string, permission: string): Promise<void> {
  await genRevokePermission(id, { permission });
}

/** 封禁 / 开启用户 (active / inactive / banned)。 */
export async function updateUserStatus(id: string, status: string): Promise<void> {
  await genUpdateUserStatus(id, { status });
}
