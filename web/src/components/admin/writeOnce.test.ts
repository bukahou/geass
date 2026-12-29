import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/core/error";
import { adminVersion } from "./adminVersion";
import { useWriting, writeOnce } from "./writeOnce";

describe("writeOnce", () => {
  it("连点只发一次, 成了让各处重取", async () => {
    let sent = 0;
    let finish = () => {};
    const request = () => {
      sent += 1;
      return new Promise<string>((ok) => (finish = () => ok("好了")));
    };
    const before = adminVersion();
    const first = writeOnce("甲", request);
    expect(useWriting.getState().what).toBe("甲");
    expect(await writeOnce("甲", request)).toBeNull();
    expect(await writeOnce("乙", request)).toBeNull();
    finish();
    expect(await first).toEqual({ done: "好了" });
    expect(sent).toBe(1);
    expect(adminVersion()).toBe(before + 1);
    expect(useWriting.getState().what).toBeNull();
  });

  it("没有响应体的接口也算成了", async () => {
    expect(await writeOnce("丙", async () => undefined)).toEqual({ done: undefined });
  });

  it("后端拒绝: 给原因并重取; 网络不好: 给再试一次, 不重取", async () => {
    const before = adminVersion();
    const refuse = () => Promise.reject(new ApiError({ code: "account_protected_manager", message: "先关掉管理员" }));
    expect(await writeOnce("丁", refuse)).toEqual({ failure: "先关掉管理员" });
    expect(adminVersion()).toBe(before + 1);
    expect(await writeOnce("丁", () => Promise.reject(new Error("Network Error")))).toEqual({ failure: "没有成功，请再试一次" });
    expect(adminVersion()).toBe(before + 1);
    expect(useWriting.getState().what).toBeNull();
  });

  it("要先再认证一次: 原样抛出让外面弹小窗, 不当成被拒, 也不重取", async () => {
    const before = adminVersion();
    const stale = new ApiError({ code: "permission_denied", message: "登录有一段时间了", reason: "reauth_required", reauthMethod: "password" });
    await expect(writeOnce("戊", () => Promise.reject(stale))).rejects.toBe(stale);
    expect(adminVersion()).toBe(before);
    expect(useWriting.getState().what).toBeNull();
  });
});
