import axios, { AxiosError, type AxiosAdapter, type AxiosResponse, type InternalAxiosRequestConfig } from "axios";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { AUTH_STORAGE_KEY } from "./authStorageKey";

const stored = new Map<string, string>();
const save = (token: string | null, refreshToken: string | null) => stored.set(AUTH_STORAGE_KEY, JSON.stringify({ state: { user: { id: "u1" }, token, refreshToken, isAuthenticated: !!token }, version: 2 }));
const saved = () => JSON.parse(stored.get(AUTH_STORAGE_KEY) ?? "null")?.state;

type Answer = { status: number; data?: unknown } | "offline";
const answer = (config: InternalAxiosRequestConfig, a: Answer): Promise<AxiosResponse> => {
  if (a === "offline") return Promise.reject(new AxiosError("Network Error", "ERR_NETWORK", config));
  const response = { ...a, data: a.data, statusText: "", headers: {}, config } as AxiosResponse;
  return a.status < 400 ? Promise.resolve(response) : Promise.reject(new AxiosError("失败", undefined, config, null, response));
};

/** 短令牌「过期」的一律 401, 续期按 renewal 回答 */
async function api(renewal: () => Answer) {
  const renewals: string[] = [];
  const adapter: AxiosAdapter = (config) => {
    if (config.url?.endsWith("/api/auth/refresh")) {
      renewals.push(JSON.parse(config.data).refreshToken);
      return answer(config, renewal());
    }
    const expired = String(config.headers.Authorization).includes("过期");
    return answer(config, expired ? { status: 401, data: { code: "unauthenticated", message: "令牌过期" } } : { status: 200, data: { ok: String(config.headers.Authorization) } });
  };
  axios.defaults.adapter = adapter;
  vi.resetModules();
  const { orvalMutator } = await import("./request");
  return { get: (options = {}) => orvalMutator<{ ok: string }>({ url: "/api/v2/me/profile", method: "GET" }, options), renewals };
}

const location = { href: "" };
beforeEach(() => {
  stored.clear();
  location.href = "/music";
  vi.stubGlobal("window", { location });
  vi.stubGlobal("localStorage", { getItem: (k: string) => stored.get(k) ?? null, setItem: (k: string, v: string) => void stored.set(k, v), removeItem: (k: string) => void stored.delete(k) });
  vi.spyOn(console, "warn").mockImplementation(() => {});
});

describe("续期", () => {
  it("续上了: 两把令牌都换成新的, 请求用新的再发一次", async () => {
    save("过期", "r1");
    const { get, renewals } = await api(() => ({ status: 200, data: { accessToken: "new", refreshToken: "r2" } }));
    expect((await Promise.all([get(), get()])).map((r) => r.ok)).toEqual(["Bearer new", "Bearer new"]);
    expect(renewals).toEqual(["r1"]);
    expect(saved()).toMatchObject({ token: "new", refreshToken: "r2" });
  });

  it("服务器说这次登录不再有效 (401): 退出", async () => {
    save("过期", "r1");
    const { get } = await api(() => ({ status: 401, data: { code: "unauthenticated", message: "请重新登录" } }));
    await expect(get()).rejects.toThrow();
    expect(saved()).toBeUndefined();
    expect(location.href).toBe("/");
  });

  it.each<[string, Answer]>([
    ["断网", "offline"],
    ["换版瞬间的 503", { status: 503, data: { code: "unavailable", message: "服务暂时不可用" } }],
    ["网关超时 504", { status: 504, data: "<html>" }],
    ["回答里没有令牌", { status: 200, data: {} }],
  ])("没续成但不是失效 —— %s: 登录留着, 只有这次请求失败, 之后还能续", async (_, failure) => {
    save("过期", "r1");
    let down = true;
    const { get } = await api(() => (down ? failure : { status: 200, data: { accessToken: "new", refreshToken: "r2" } }));
    await expect(get()).rejects.toThrow();
    expect(saved()).toMatchObject({ refreshToken: "r1", isAuthenticated: true });
    expect(location.href).toBe("/music");
    down = false;
    expect((await get()).ok).toBe("Bearer new");
  });

  it("正在离开页面的请求不去续期: 续到的令牌来不及存下, 旧的又已经作废", async () => {
    save("过期", "r1");
    const { get, renewals } = await api(() => ({ status: 200, data: { accessToken: "new", refreshToken: "r2" } }));
    await expect(get({ fetchOptions: { keepalive: true } })).rejects.toThrow();
    expect(renewals).toEqual([]);
    expect(saved()).toMatchObject({ refreshToken: "r1", isAuthenticated: true });
  });

  it("续期途中别的标签页退出了: 不把登录写回来", async () => {
    save("过期", "r1");
    const { get } = await api(() => {
      save(null, null);
      return { status: 200, data: { accessToken: "new", refreshToken: "r2" } };
    });
    await get();
    expect(saved()).toMatchObject({ token: null, refreshToken: null });
  });

  it("续期被拒, 但别的标签页刚重新登录过: 用那一份, 不把它清掉", async () => {
    save("过期", "r1");
    const { get } = await api(() => {
      save("刚登录的", "r9");
      return { status: 401, data: { code: "unauthenticated", message: "请重新登录" } };
    });
    expect((await get()).ok).toBe("Bearer 刚登录的");
    expect(saved().refreshToken).toBe("r9");
  });

  /** 浏览器的 Web Locks: 一个做完才轮到下一个 */
  const lockable = () => {
    let last: Promise<unknown> = Promise.resolve();
    const request = (_: string, fn: () => Promise<unknown>) => (last = last.catch(() => {}).then(fn));
    vi.stubGlobal("window", { location, navigator: { locks: { request } } });
  };

  it("正在改密 (整套登录就要换掉): 别的请求等新的存好直接用, 不拿旧的去续", async () => {
    lockable();
    save("过期", "r1");
    const { get, renewals } = await api(() => ({ status: 401, data: { code: "unauthenticated", message: "请重新登录" } }));
    const { withCrossTabLock } = await import("./renewal");
    let changed = () => {};
    const changing = withCrossTabLock(() => new Promise<void>((done) => (changed = done)));
    const other = get();
    await new Promise((soon) => setTimeout(soon, 20));
    save("改密后的", "r9");
    changed();
    await changing;
    expect((await other).ok).toBe("Bearer 改密后的");
    expect(renewals).toEqual([]);
    expect(location.href).toBe("/music");
  });

  it("改密的请求自己碰上短令牌过期: 照样续, 不等自己占着的锁", async () => {
    lockable();
    save("过期", "r1");
    const { get } = await api(() => ({ status: 200, data: { accessToken: "new", refreshToken: "r2" } }));
    const { withCrossTabLock } = await import("./renewal");
    expect((await withCrossTabLock(() => get({ holdsRenewalLock: true }))).ok).toBe("Bearer new");
  });
});
