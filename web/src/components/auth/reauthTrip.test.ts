import { beforeEach, describe, expect, it, vi } from "vitest";

const kept = new Map<string, string>();
beforeEach(() => {
  kept.clear();
  vi.resetModules();
  vi.stubGlobal("sessionStorage", { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v), removeItem: (k: string) => void kept.delete(k) });
});

async function signedInAs(id: string | null) {
  const { useAuthStore } = await import("@/store/authStore");
  useAuthStore.setState({ user: id ? ({ id } as never) : null });
  return import("./reauthTrip");
}

describe("去第三方那边再认证一次", () => {
  it("出发时记下是谁、要回到哪; 回来只取得到一次", async () => {
    const { leaveForReauth, takeReauthTrip } = await signedInAs("u1");
    leaveForReauth("/admin/users?new=1");
    expect(takeReauthTrip()).toEqual({ userId: "u1", next: "/admin/users?new=1" });
    expect(takeReauthTrip()).toBeNull();
    expect(kept.size).toBe(0);
  });

  it("没登录的、存着的东西坏了的: 当成普通登录", async () => {
    const { leaveForReauth, takeReauthTrip } = await signedInAs(null);
    leaveForReauth("/admin/users");
    expect(takeReauthTrip()).toBeNull();
    for (const broken of ["{", "1", '{"userId":"u1"}']) {
      kept.set("geass-reauth", broken);
      expect(takeReauthTrip(), broken).toBeNull();
    }
  });

  it("同一个人接着做; 换了一个人去首页; 普通登录不受影响", async () => {
    const { nextAfterTrip } = await signedInAs("u1");
    const trip = { userId: "u1", next: "/admin/users?new=1" };
    expect(nextAfterTrip(trip, "u1", trip.next)).toBe(trip.next);
    expect(nextAfterTrip(trip, "u2", trip.next)).toBe("/");
    expect(nextAfterTrip(null, "u2", "/me/history")).toBe("/me/history");
  });
});
