import { beforeEach, describe, expect, it, vi } from "vitest";
import { takeRecoveryToken } from "./recoveryLink";

const TOKEN = "aB3_-".repeat(6);

/** 地址栏: replaceState 真的会改掉 location, 与浏览器一样 */
function openAddress(address: string) {
  const location = { pathname: "", search: "", hash: "" };
  const show = (to: string) => {
    const url = new URL(to, "https://geass.invalid");
    Object.assign(location, { pathname: url.pathname, search: url.search, hash: url.hash });
  };
  show(address);
  const replaceState = vi.fn((_state: unknown, _title: string, to: string) => show(to));
  const pushState = vi.fn();
  vi.stubGlobal("window", { location, history: { replaceState, pushState } });
  return { location, replaceState, pushState };
}

beforeEach(() => vi.unstubAllGlobals());

describe("信里的找回链接", () => {
  it("取出随机串, 地址栏里马上就没有了, 也不多留一条历史记录", () => {
    const { location, replaceState, pushState } = openAddress(`/recovery?next=%2Fvideo#token=${TOKEN}`);
    expect(takeRecoveryToken()).toBe(TOKEN);
    expect(location.pathname + location.search + location.hash).toBe("/recovery?next=%2Fvideo");
    expect(replaceState).toHaveBeenCalledTimes(1);
    expect(pushState).not.toHaveBeenCalled();
  });

  it("只取得到一次", () => {
    openAddress(`/recovery#token=${TOKEN}`);
    expect(takeRecoveryToken()).toBe(TOKEN);
    expect(takeRecoveryToken()).toBeNull();
  });

  it("没有随机串就不动地址栏; 是空的当没有, 照样去掉", () => {
    for (const address of ["/recovery", "/recovery#top"]) {
      const { replaceState } = openAddress(address);
      expect(takeRecoveryToken()).toBeNull();
      expect(replaceState).not.toHaveBeenCalled();
    }
    const { location } = openAddress("/recovery#token=");
    expect(takeRecoveryToken()).toBeNull();
    expect(location.hash).toBe("");
  });
});
