import { describe, expect, it } from "vitest";
import { isAdminPath, loginHref, ME_LINKS, meLinksFor, requiresLogin } from "./routes";
import { safeNext } from "./safeNext";

describe("要登录才能进的页面", () => {
  it("后台、我的、私密区要登录", () => {
    for (const p of ["/admin", "/admin/watch", "/me/history", "/private"]) expect(requiresLogin(p), p).toBe(true);
  });

  it("按整段路径认, 不按开头几个字", () => {
    for (const p of ["/", "/video", "/administrator", "/menu"]) expect(requiresLogin(p), p).toBe(false);
    expect(isAdminPath("/administrator")).toBe(false);
  });

  it("登录后回到原来的后台页面", () => {
    expect(loginHref("/admin/watch")).toBe("/login?next=%2Fadmin%2Fwatch");
    // 查询参数也要原样回来: 收藏的地址里带着筛选条件
    const saved = "/admin/works?scope=all&q=a%26b&open=av:1";
    expect(safeNext(new URLSearchParams(loginHref(saved).split("?")[1]).get("next"))).toBe(saved);
  });
});

describe("「我的」里有哪些入口", () => {
  it("账号与安全只给本站账号; 第三方账号、还不知道是哪一种的都没有, 别的入口不少", () => {
    const keys = (authType?: "password" | "federated") => meLinksFor(authType).map((l) => l.key);
    expect(keys("password")).toEqual(ME_LINKS.map((l) => l.key));
    for (const authType of ["federated", undefined] as const) expect(keys(authType), authType).toEqual(ME_LINKS.map((l) => l.key).filter((key) => key !== "security"));
  });
});
