/**
 * 个人信息页上列出的权限: 契约里的每一项 (顺序同契约), 有「全部权限」的只写那一条。
 * ⚠️ 契约之外的值不显示, ⛔ 不在前端编造新档位。
 */
import { PermissionKey } from "@/api/v2/generated/model/permissionKey";
import { hasPermission } from "@/components/shell/usePermissions";

/** 单项权限的文案键是 me.perm.<值>, 全部权限是 me.perm.all */
export const SINGLE_PERMISSIONS = Object.values(PermissionKey).filter((key) => key !== PermissionKey.All);

export function permissionLabelKeys(held: string[]): string[] {
  if (hasPermission(held, PermissionKey.All)) return ["perm.all"];
  return SINGLE_PERMISSIONS.filter((key) => hasPermission(held, key)).map((key) => `perm.${key}`);
}
