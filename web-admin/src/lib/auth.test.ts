import { describe, expect, it } from "vitest";
import { hasPermission, PERM_ALL, PERM_USER_MANAGE, type AdminUser } from "./auth";

const user = (permissions: string[]) => ({ permissions }) as unknown as AdminUser;

describe("hasPermission —— 只精确匹配与单个 *", () => {
  it("精确匹配与超级管理员", () => {
    expect(hasPermission(user([PERM_USER_MANAGE]), PERM_USER_MANAGE)).toBe(true);
    expect(hasPermission(user([PERM_ALL]), PERM_USER_MANAGE)).toBe(true);
  });
  it("不做部分通配, 也不做前缀匹配", () => {
    expect(hasPermission(user(["user:*"]), PERM_USER_MANAGE)).toBe(false);
    expect(hasPermission(user(["user:manage:extra"]), PERM_USER_MANAGE)).toBe(false);
    expect(hasPermission(user(["user"]), PERM_USER_MANAGE)).toBe(false);
  });
  it("没有用户或没有权限列表时为 false", () => {
    expect(hasPermission(null, PERM_USER_MANAGE)).toBe(false);
    expect(hasPermission({} as AdminUser, PERM_USER_MANAGE)).toBe(false);
  });
});
