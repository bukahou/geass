import { beforeEach, describe, expect, it, vi } from "vitest";
import { AUTH_STORAGE_KEY } from "@/api/core/authStorageKey";
import type { AuthUser } from "@/api/v2/generated/model";

// 几个标签页: 各有各的内存 (模块各装一份), 共用一份 localStorage。
const stored = new Map<string, string>();
const writes = vi.fn();
const storage = {
  getItem: (k: string) => stored.get(k) ?? null,
  setItem: (k: string, v: string) => {
    writes(k);
    stored.set(k, v);
  },
  removeItem: (k: string) => void stored.delete(k),
};

const user = (extra: Partial<AuthUser> = {}) => ({ id: "u1", username: "rin", name: "凛", permissions: ["content:adult"], ...extra }) as unknown as AuthUser;
const saved = () => JSON.parse(stored.get(AUTH_STORAGE_KEY) ?? "null")?.state;
/** 别的标签页写了什么 (续期、登录、退出都是整份写回) */
const writtenElsewhere = (state: Record<string, unknown>) => stored.set(AUTH_STORAGE_KEY, JSON.stringify({ state, version: 2 }));

async function openTab() {
  vi.resetModules();
  const heard: ((e: { key: string | null }) => void)[] = [];
  const shown: ((e: { persisted: boolean }) => void)[] = [];
  const listeners: Record<string, unknown[]> = { storage: heard, pageshow: shown };
  vi.stubGlobal("window", { addEventListener: (type: string, fn: unknown) => listeners[type]?.push(fn), location: {} });
  const { useAuthStore } = await import("./authStore");
  /** 浏览器告诉这一页: 别的标签页动了存储 */
  return { state: () => useAuthStore.getState(), hear: (key: string | null = AUTH_STORAGE_KEY) => heard.forEach((fn) => fn({ key })), /** 后退回来: 整页从缓存里恢复 (persisted), 或重新打开 */ show: async (persisted: boolean) => {
      shown.forEach((fn) => fn({ persisted }));
      await new Promise((resolve) => setTimeout(resolve));
    } };
}

beforeEach(() => {
  stored.clear();
  writes.mockClear();
  vi.stubGlobal("localStorage", storage);
});

describe("几个标签页共用一份登录态", () => {
  it("别的页续过期之后, 这一页更新资料不把旧令牌写回去", async () => {
    const tab = await openTab();
    tab.state().login(user(), "旧短令牌", "旧续期令牌");
    writtenElsewhere({ ...saved(), token: "新短令牌", refreshToken: "新续期令牌" });
    // 连通知都还没收到
    tab.state().updateUser({ name: "改了名" });
    expect(saved()).toMatchObject({ token: "新短令牌", refreshToken: "新续期令牌", user: { name: "改了名" } });
    expect(tab.state()).toMatchObject({ token: "新短令牌", refreshToken: "新续期令牌" });
  });

  it("资料没变就不写存储", async () => {
    const tab = await openTab();
    tab.state().login(user(), "a", "r");
    writes.mockClear();
    tab.state().updateUser(user());
    expect(writes).not.toHaveBeenCalled();
    tab.state().updateUser({ permissions: [] });
    expect(saved().user.permissions).toEqual([]);
  });

  it("别的页续期、换了人, 这一页跟着变, 而且只读不写", async () => {
    const tab = await openTab();
    tab.state().login(user(), "a", "r");
    writes.mockClear();
    writtenElsewhere({ user: user({ id: "u2" }), token: "a2", refreshToken: "r2", isAuthenticated: true });
    tab.hear();
    expect(tab.state()).toMatchObject({ token: "a2", refreshToken: "r2", user: { id: "u2" }, isAuthenticated: true });
    expect(writes).not.toHaveBeenCalled();
  });

  it.each([
    ["写成空的 (点了退出)", () => writtenElsewhere({ user: null, token: null, refreshToken: null, isAuthenticated: false })],
    ["整份删掉 (登录失效)", () => void stored.delete(AUTH_STORAGE_KEY)],
  ])("别的页退出了 —— %s: 这一页也退出, 晚到的资料不把登录带回来", async (_, signOutElsewhere) => {
    const tab = await openTab();
    tab.state().login(user(), "a", "r");
    signOutElsewhere();
    tab.hear();
    expect(tab.state()).toMatchObject({ user: null, token: null, refreshToken: null, isAuthenticated: false });
    tab.state().updateUser({ name: "晚到的" });
    expect(saved()?.refreshToken ?? null).toBeNull();
    expect(tab.state().isAuthenticated).toBe(false);
  });

  it("改好密码退出: 只有这一页记得为什么退出, 不写进存储; 别的页跟着退出, 什么都不说; 登录之后就忘掉", async () => {
    const [tab, other] = [await openTab(), await openTab()];
    tab.state().login(user(), "a", "r");
    other.hear();
    tab.state().logout({ breached: true });
    other.hear();
    expect(tab.state()).toMatchObject({ isAuthenticated: false, passwordChanged: { breached: true } });
    expect(other.state()).toMatchObject({ isAuthenticated: false, refreshToken: null, passwordChanged: null });
    expect(stored.get(AUTH_STORAGE_KEY)).not.toContain("passwordChanged");
    tab.state().login(user(), "a2", "r2");
    tab.state().logout();
    expect(tab.state().passwordChanged).toBeNull();
  });

  it("别的页换了账号, 这一页晚到的旧账号资料不混进新账号", async () => {
    const tab = await openTab();
    tab.state().login(user(), "a", "r");
    writtenElsewhere({ user: user({ id: "u2", name: "另一个人" }), token: "a2", refreshToken: "r2", isAuthenticated: true });
    tab.state().updateUser(user({ name: "凛的新名字" }));
    expect(saved().user).toMatchObject({ id: "u2", name: "另一个人" });
  });

  it("别的键变了不理会", async () => {
    const tab = await openTab();
    tab.state().login(user(), "a", "r");
    writtenElsewhere({ ...saved(), token: "a2" });
    tab.hear("geass-theme");
    expect(tab.state().token).toBe("a");
  });
});

describe("后退回来时整页从缓存里恢复", () => {
  it("离开的时候登录了: 恢复之后是登录着的; 退出了: 恢复之后也退出。只读不写", async () => {
    const tab = await openTab();
    writtenElsewhere({ user: user(), token: "a", refreshToken: "r", isAuthenticated: true });
    // 不在事件处理的途中读: Next 的路由也在这个事件里恢复, 那时发起的跳转会被它丢掉
    const settled = tab.show(true);
    expect(tab.state().isAuthenticated).toBe(false);
    await settled;
    expect(tab.state()).toMatchObject({ isAuthenticated: true, token: "a", user: { id: "u1" } });
    stored.delete(AUTH_STORAGE_KEY);
    await tab.show(true);
    expect(tab.state()).toMatchObject({ isAuthenticated: false, user: null, token: null, refreshToken: null });
    expect(writes).not.toHaveBeenCalled();
  });
});

describe("登录多久有效只听服务器的", () => {
  it("网页不自己到点登出: 很久以前登录的, 打开仍是登录状态", async () => {
    writtenElsewhere({ user: user(), token: "a", refreshToken: "r", isAuthenticated: true, tokenExpiry: Date.parse("2026-01-01T00:00:00Z") });
    const tab = await openTab();
    expect(tab.state().isAuthenticated).toBe(true);
    expect(saved().refreshToken).toBe("r");
  });
});
