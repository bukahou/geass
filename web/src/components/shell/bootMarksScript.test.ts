// 首帧标记的内联脚本: 真的执行一遍, 只有本机登录过才写标记, 读不到、读坏了都当没登录过。
import { describe, expect, it } from "vitest";
import { AUTH_STORAGE_KEY } from "@/api/core/authStorageKey";
import { NOTHING_TO_CONTINUE_KEY } from "./bootMarks";
import { BOOT_MARKS_SCRIPT } from "./bootMarksScript";

function run(stored: Record<string, string> | "blocked") {
  const marks = new Map<string, string>();
  const timers: { fn: () => void; ms: number }[] = [];
  const localStorage = {
    getItem(key: string) {
      if (stored === "blocked") throw new Error("存储被禁用");
      return stored[key] ?? null;
    },
  };
  const document = { documentElement: { setAttribute: (name: string, value: string) => marks.set(name, value), removeAttribute: (name: string) => marks.delete(name) } };
  new Function("localStorage", "document", "setTimeout", BOOT_MARKS_SCRIPT)(localStorage, document, (fn: () => void, ms: number) => timers.push({ fn, ms }));
  return { marks, timers };
}
const markOf = (stored: Record<string, string> | "blocked") => run(stored).marks.get("data-member") ?? null;
const signedIn = JSON.stringify({ state: { isAuthenticated: true, token: "x" }, version: 2 });

describe("首帧标记: 这台机器上登录过没有", () => {
  it("登录过才写", () => {
    expect(markOf({ [AUTH_STORAGE_KEY]: signedIn })).toBe("");
  });

  it("没登录过、退出了、存的不是能读的东西、存储被禁用: 都不写, 也不报错", () => {
    expect(markOf({})).toBeNull();
    expect(markOf({ [AUTH_STORAGE_KEY]: JSON.stringify({ state: { isAuthenticated: false }, version: 2 }) })).toBeNull();
    for (const broken of ["", "{", "null", "1", "{}"]) expect(markOf({ [AUTH_STORAGE_KEY]: broken }), broken).toBeNull();
    expect(markOf("blocked")).toBeNull();
  });

  it("上次没有可接着看的: 另外标出来, 首帧不给它留位置", () => {
    expect(markOf({ [AUTH_STORAGE_KEY]: signedIn, [NOTHING_TO_CONTINUE_KEY]: "1" })).toBe("nothing-to-continue");
    expect(markOf({ [NOTHING_TO_CONTINUE_KEY]: "1" })).toBeNull();
  });
});

describe("首帧标记: 脚本还没接手", () => {
  it("谁都有, 存储被禁用也有; 脚本一直没接手时自己摘掉, 不会一直藏着图", () => {
    const cases: Parameters<typeof run>[0][] = [{}, { [AUTH_STORAGE_KEY]: signedIn }, "blocked"];
    for (const stored of cases) {
      const { marks, timers } = run(stored);
      expect(marks.has("data-booting")).toBe(true);
      expect(timers).toHaveLength(1);
      expect(timers[0].ms).toBeLessThanOrEqual(10_000);
      timers[0].fn();
      expect(marks.has("data-booting")).toBe(false);
    }
  });
});
