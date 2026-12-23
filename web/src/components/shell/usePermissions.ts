"use client";

/**
 * 有没有某项权限 —— 前端只有这一处判断, 值取自契约枚举 PermissionKey (⛔ 不手写字符串)。
 *
 * ⛔ 只精确匹配与单个 `*`, 不做 `content:*` 这类部分通配 —— 与后端同一条规则:
 *   前端比后端宽松 = 按钮能点但 403, 比后端严格 = 有权限却看不到入口。
 * ⚠️ 这是【渲染判断】不是门禁: 决定显不显示入口, 真正的门禁在网关。
 */
import { PermissionKey } from "@/api/v2/generated/model/permissionKey";
import { useAuthStore } from "@/store/authStore";

/** held 为空 (没登录, 或登录了没有权限) 时什么都没有 */
export const hasPermission = (held: string[] | undefined, key: PermissionKey): boolean =>
  !!held && (held.includes(PermissionKey.All) || held.includes(key));

/** 当前用户有没有某个权限 —— 返回一个判断函数, 一次渲染里可以判多个。 */
export function usePermissions(): (key: PermissionKey) => boolean {
  const user = useAuthStore((state) => state.user);
  return (key) => hasPermission(user?.permissions, key);
}
