"use client";

/** 当前账号看得到的个人入口 (侧栏 / 窄屏页签 / 头像菜单共用, 不会一边多一边少) */
import { ME_LINKS, type MeLink } from "@/components/shell/routes";
import { useUserPermissions } from "@/store/authStore";

export function useMeLinks(): MeLink[] {
  const perms = useUserPermissions();
  return ME_LINKS.filter((l) => !l.requires || perms.includes("*") || perms.includes(l.requires));
}
