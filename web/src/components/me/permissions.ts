/**
 * 界面上出现的权限 (个人信息 / 人员管理共用)。
 * ⚠️ 与 iOS UserManagementPage 同一份三项; 后端还有别的权限值时这里不显示, ⛔ 不在前端编造新档位。
 */
export const PERMISSIONS = ["content:adult", "content:manage", "user:manage"] as const;
export type Permission = (typeof PERMISSIONS)[number];

/** 与 useHasPermission 同一规则: 精确匹配或单个 * */
export const grants = (perms: string[] | undefined, perm: string) => !!perms && (perms.includes("*") || perms.includes(perm));
