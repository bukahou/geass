import { describe, expect, it } from "vitest";
import ja from "../../../messages/ja.json";
import zh from "../../../messages/zh.json";
import { PermissionKey } from "@/api/v2/generated/model/permissionKey";
import { SINGLE_PERMISSIONS, permissionLabelKeys } from "@/components/me/permissions";
import { hasPermission } from "./usePermissions";

describe("有没有某项权限", () => {
  it("只认恰好相同的值和单个 *", () => {
    for (const key of Object.values(PermissionKey)) {
      expect(hasPermission([], key), key).toBe(false);
      expect(hasPermission([key], key), key).toBe(true);
      expect(hasPermission([PermissionKey.All], key), key).toBe(true);
    }
    for (const near of ["content:*", "content", "content:", "*:adult", "content:adult:extra", "content:adul"]) {
      expect(hasPermission([near], PermissionKey.ContentAdult), near).toBe(false);
    }
    expect(hasPermission([PermissionKey.UserManage], PermissionKey.ContentAdult)).toBe(false);
  });
});

describe("个人信息页上的权限", () => {
  it("有全部权限的只写那一条, 其余按契约的顺序", () => {
    expect(permissionLabelKeys([])).toEqual([]);
    expect(permissionLabelKeys(["user:manage", "content:adult"])).toEqual(["perm.content:adult", "perm.user:manage"]);
    expect(permissionLabelKeys(["content:adult", "*"])).toEqual(["perm.all"]);
    expect(permissionLabelKeys(["node:drain"])).toEqual([]);
  });

  it("契约里的每一项权限, 中日文都有叫法", () => {
    for (const [lang, texts] of Object.entries({ zh, ja })) {
      const names: Record<string, string> = texts.me.perm;
      for (const key of ["all", ...SINGLE_PERMISSIONS]) expect(names[key], `${lang} me.perm.${key}`).toBeTruthy();
    }
  });
});
