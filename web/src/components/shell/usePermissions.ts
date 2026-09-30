"use client";

/**
 * 当前用户有没有某个权限 —— 返回一个判断函数, 一次渲染里可以判多个。
 *
 * ⛔ 只精确匹配与单个 `*`, 不做部分通配 —— 与后端同一条规则 (见 authStore.useHasPermission)。
 * ⚠️ 这是【渲染判断】不是门禁: 决定"显不显示入口", 真正的门禁在网关。
 */
import { useUserPermissions } from "@/store/authStore";

export function usePermissions(): (perm: string) => boolean {
  const perms = useUserPermissions();
  return (perm) => perms.includes("*") || perms.includes(perm);
}
