import { describe, expect, it } from "vitest";
import { safeNext } from "./safeNext";

describe("safeNext —— 登录后回跳只放行本站路径", () => {
  it("本站路径原样 (规范化后) 放行", () => {
    expect(safeNext("/anime/1")).toBe("/anime/1");
    expect(safeNext("/search?q=a#top")).toBe("/search?q=a#top");
    expect(safeNext("/")).toBe("/");
  });

  // 每一条都是「前缀看着像本站路径, 浏览器却会跳去别的源」的写法
  it.each([
    "//evil.example",
    "/\\evil.example",
    "/\t/evil.example",
    "/\n/evil.example",
    "/\r/evil.example",
    "/\t\\evil.example",
    "https://evil.example",
    "javascript:alert(1)",
    "evil.example",
  ])("拒绝 %j", (next) => {
    expect(safeNext(next)).toBe("/");
  });

  it("不回到登录相关页面本身", () => {
    expect(safeNext("/login")).toBe("/");
    expect(safeNext("/login/forgot")).toBe("/");
    expect(safeNext("/auth/callback")).toBe("/");
    for (const page of ["/register", "/recovery", "/setup"]) {
      expect(safeNext(page), page).toBe("/");
      expect(safeNext(`${page}/x`), page).toBe("/");
      expect(safeNext(`${page}?next=%2Fvideo#token=x`), page).toBe("/");
    }
  });

  it("按整段路径认, 只是开头相同的照样放行", () => {
    for (const path of ["/recovery-notes", "/setups", "/registered", "/authors"]) expect(safeNext(path)).toBe(path);
  });

  it("空值回首页", () => {
    expect(safeNext(null)).toBe("/");
    expect(safeNext("")).toBe("/");
  });
});
