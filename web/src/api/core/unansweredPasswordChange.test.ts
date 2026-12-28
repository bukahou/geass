import { AxiosError } from "axios";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { changePassword } from "@/api/auth";
import { changeMyPassword } from "@/api/v2/generated/me/me";
import { useAuthStore } from "@/store/authStore";
import type { AuthUser } from "@/api/v2/generated/model";
import { ApiError } from "./error";
import { awaitPasswordChange, forgetPasswordChange, unansweredPasswordChange } from "./unansweredPasswordChange";

vi.mock("@/api/v2/generated/me/me", () => ({ changeMyPassword: vi.fn() }));

const kept = new Map<string, string>();
const storage = { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v), removeItem: (k: string) => void kept.delete(k) };

beforeEach(() => {
  kept.clear();
  vi.useRealTimers();
  vi.stubGlobal("sessionStorage", storage);
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {}, removeItem: () => {} });
  vi.stubGlobal("window", { location: { pathname: "/me/security" }, addEventListener: () => {} });
});

const change = () => changePassword({ code: "123456", newPassword: "a new password" }, "zh", (result) => result);

describe("改密码没等到回答", () => {
  it("等回答的时候就记着 (这时刷新页面也认得出)", async () => {
    let during: string | null = null;
    vi.mocked(changeMyPassword).mockImplementation(async () => {
      during = unansweredPasswordChange();
      return { passwordBreached: false, breachChecked: true, signInAgain: true };
    });
    await change();
    expect(during).toBe("/me/security");
    expect(unansweredPasswordChange()).toBeNull();
  });

  it.each([
    ["断网、超时", new AxiosError("Network Error"), true],
    ["服务端出错", new ApiError({ code: "internal", message: "" }, 502), true],
    ["登录失效", new Error("Session expired"), true],
    ["登录失效 (别的标签页先退出了)", new ApiError({ code: "unauthenticated", message: "" }, 401), true],
    ["验证码不对: 没改", new ApiError({ code: "invalid_argument", message: "", reason: "invalid_code" }, 400), false],
    ["太频繁: 没改", new ApiError({ code: "resource_exhausted", message: "", reason: "throttled" }, 429), false],
  ])("%s", async (_, error, remembered) => {
    vi.mocked(changeMyPassword).mockRejectedValue(error);
    await expect(change()).rejects.toBe(error);
    expect(unansweredPasswordChange() !== null).toBe(remembered);
  });

  it("重新登录、自己退出之后就忘掉", () => {
    awaitPasswordChange();
    useAuthStore.getState().login({ id: "u1" } as AuthUser, "a", "r");
    expect(unansweredPasswordChange()).toBeNull();
    awaitPasswordChange();
    useAuthStore.getState().logout();
    expect(unansweredPasswordChange()).toBeNull();
  });

  it("过了一小时不算; 存着的看不懂、存储用不了时当没有", () => {
    vi.useFakeTimers();
    awaitPasswordChange();
    vi.advanceTimersByTime(59 * 60_000);
    expect(unansweredPasswordChange()).toBe("/me/security");
    vi.advanceTimersByTime(2 * 60_000);
    expect(unansweredPasswordChange()).toBeNull();
    for (const key of kept.keys()) kept.set(key, "{");
    expect(unansweredPasswordChange()).toBeNull();
    vi.stubGlobal("sessionStorage", undefined);
    awaitPasswordChange();
    forgetPasswordChange();
    expect(unansweredPasswordChange()).toBeNull();
  });
});
