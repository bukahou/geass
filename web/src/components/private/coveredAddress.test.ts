import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useVeil } from "./veil";

/** 浏览器的历史与地址: 只做这里用到的 (写一条、换掉这一条), 每次写进去的地址都记下 —— 浏览器的历史记录里就会有它们 */
function browser(start: string) {
  const entries: { url: string; state: unknown }[] = [{ url: start, state: { __NA: true } }];
  const written: string[] = [];
  const at = () => entries[entries.length - 1];
  const abs = (url: string | URL) => new URL(url, "https://geass.example").href.replace("https://geass.example", "");
  const history = {
    get state() {
      return at().state;
    },
    pushState(state: unknown, _: string, url: string | URL) {
      written.push(abs(url));
      entries.push({ url: abs(url), state });
    },
    replaceState(state: unknown, _: string, url: string | URL) {
      written.push(abs(url));
      entries[entries.length - 1] = { url: abs(url), state };
    },
  };
  const session = new Map<string, string>();
  vi.stubGlobal("history", history);
  vi.stubGlobal("location", {
    get href() {
      return `https://geass.example${at().url}`;
    },
  });
  vi.stubGlobal("sessionStorage", { getItem: (k: string) => session.get(k) ?? null, setItem: (k: string, v: string) => session.set(k, v), removeItem: (k: string) => session.delete(k) });
  return { history, entries, written, session, url: () => at().url };
}

/** 每个测试一份新的模块: 「装过了」是模块里的状态 */
async function load(start: string, revealed: boolean) {
  const b = browser(start);
  vi.resetModules();
  const veil = await import("./veil");
  veil.useVeil.setState({ revealed });
  const m = await import("./coveredAddress");
  m.installAddressCover();
  return { ...b, ...m, setRevealed: (v: boolean) => veil.useVeil.setState({ revealed: v }) };
}

const NA = { __NA: true };
const WORD = "/private/search?q=ABC-123&type=av";

beforeEach(() => useVeil.setState({ revealed: false }));
afterEach(() => vi.unstubAllGlobals());

describe("遮着时地址里留什么", () => {
  const cases: [string, string, string][] = [
    ["搜索词", "/private/search?q=%E6%A2%A6&type=av", "/private/search?type=av"],
    ["主演 / 系列 / 厂牌的名字", "/private/by?type=av&field=actress&value=%E6%9F%90%E4%BA%BA&label=%E4%B8%BB%E6%BC%94&name=x&tag=3", "/private/by?type=av&field=actress&tag=3"],
    ["分类页里按主演筛", "/private?type=av&view=all&actress=%E6%9F%90%E4%BA%BA", "/private?type=av&view=all"],
    ["音声的出品方", "/private?type=voice&studio=%E6%9F%90%E7%A4%BE&season=2&sub=hanmai", "/private?type=voice&season=2&sub=hanmai"],
    ["以后新加的参数: 没登记就遮", "/private?type=av&whatever=x#y", "/private?type=av"],
    ["只有编号的不动", "/private/av/12?play=1&ep=3", "/private/av/12?play=1&ep=3"],
    ["没有参数的不动", "/private/me/history", "/private/me/history"],
    ["公开的搜索不动", "/search?q=%E6%A2%A6", "/search?q=%E6%A2%A6"],
    ["名字只是开头相同的路径不动", "/private-x?q=1", "/private-x?q=1"],
  ];
  it.each(cases)("%s", async (_, real, shown) => {
    const { coveredHref } = await import("./coveredAddress");
    expect(coveredHref(real)).toBe(shown);
  });
});

describe("写进浏览器历史的地址", () => {
  it("遮着时跳到带词的地址: 历史里从头到尾没有那个词, 真地址记在这一条上", async () => {
    const b = await load("/private", false);
    b.history.pushState(NA, "", WORD);
    expect(b.written).toEqual(["/private/search?type=av"]);
    expect(b.realAddress()).toBe(WORD);
  });

  it("揭开时照写原样", async () => {
    const b = await load("/private", true);
    b.history.pushState(NA, "", WORD);
    expect(b.url()).toBe(WORD);
    expect(b.history.state).toEqual(NA);
  });

  it("遮住 → 揭开: 地址原样回来, 记号去掉", async () => {
    const b = await load(WORD, true);
    b.setRevealed(false);
    b.rewriteAddress();
    expect(b.url()).toBe("/private/search?type=av");
    b.setRevealed(true);
    b.rewriteAddress();
    expect(b.url()).toBe(WORD);
    expect(b.history.state).toEqual(NA);
  });

  it("遮着时反复写同一个地址 (刷新、后退回来): 记着的真地址不丢", async () => {
    const b = await load(WORD, false);
    b.rewriteAddress();
    b.rewriteAddress();
    b.history.replaceState({ ...(b.history.state as object) }, "", "/private/search?type=av");
    expect(b.url()).toBe("/private/search?type=av");
    expect(b.realAddress()).toBe(WORD);
  });

  it("换到别的地址: 上一条的真地址不跟过去", async () => {
    const b = await load(WORD, false);
    b.rewriteAddress();
    b.history.replaceState({ ...(b.history.state as object) }, "", "/private?type=av");
    expect(b.realAddress()).toBe("/private?type=av");
    expect(b.history.state).toEqual(NA);
  });

  it("离开私密区: 公开的地址照写", async () => {
    const b = await load(WORD, false);
    b.history.pushState(NA, "", "/search?q=x");
    expect(b.url()).toBe("/search?q=x");
  });
});

describe("去登录再回来", () => {
  it("登录页的地址里没有那个词, 回来之后真地址还在", async () => {
    const b = await load(WORD, true);
    expect(b.leaveForLogin()).toBe("/private/search?type=av");
    b.history.replaceState(NA, "", "/login?next=%2Fprivate%2Fsearch%3Ftype%3Dav");
    b.setRevealed(false);
    b.history.replaceState(NA, "", "/private/search?type=av");
    b.returnFromLogin();
    expect(b.url()).toBe("/private/search?type=av");
    expect(b.realAddress()).toBe(WORD);
  });

  it("登录后去了别处: 记着的地址作废, 之后不会冒出来", async () => {
    const b = await load(WORD, true);
    b.leaveForLogin();
    b.history.replaceState(NA, "", "/private");
    b.returnFromLogin();
    b.history.replaceState(NA, "", "/private/search?type=av");
    b.returnFromLogin();
    expect(b.realAddress()).toBe("/private/search?type=av");
  });

  it("不带内容的地址照旧; 存不了时宁可带着词也不弄丢", async () => {
    const b = await load("/admin/works?q=x", true);
    expect(b.leaveForLogin()).toBe("/admin/works?q=x");
    const c = await load(WORD, true);
    vi.stubGlobal("sessionStorage", {
      setItem: () => {
        throw new Error("不可用");
      },
    });
    expect(c.leaveForLogin()).toBe(WORD);
  });
});
