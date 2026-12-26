/**
 * 私密区遮着的时候, 浏览器地址栏里也不留内容: 搜的词、主演 / 系列 / 厂牌的名字都写在网址的参数里, 遮罩盖不到那里。
 *
 *   /private/search?q=某某&type=av   遮着时显示  /private/search?type=av
 *
 * ⭐ 真正的地址记在【这一条历史自己】的 state 里 (看不见, 刷新、后退都还在), 揭开时放回来。
 * ⭐ 页面与路由一直拿着真正的地址: 遮住再揭开, 列表与滚动位置都不动; 只有刷新或后退回来的那一次要重新打开 (见 AddressCover)。
 * ⭐ 在写进历史【之前】换掉, 而不是写完再改: 浏览器把每次写进去的地址都记进历史记录, 写完再改那个词就已经留下了。
 *   所以包一层 pushState / replaceState —— 站内跳转不管从哪里来 (链接、搜索面板、换筛选) 最后都走它们。
 *
 * ⚠️ 做不到的 (浏览器不让网页改): 揭开时已经留在历史记录里的地址; 从外面直接打开的地址 (浏览器先记下、网页才运行);
 *   后退到一条没遮过的地址时, 地址栏会先闪一下它再换掉。
 */
import { useVeil } from "./veil";

/** 遮着时照留的参数: 类型、视图、编号、开关, 看不出搜了什么、看的是谁。⚠️ 新加的参数没登记在这里就会被遮 */
const HARMLESS = new Set(["type", "view", "sort", "tag", "field", "sub", "season", "nostudio", "play", "ep"]);

/** 这一条历史真正的地址, 记在它的 state 里 */
const REAL = "geassRealAddress";
/** 去登录之前的地址, 放在本标签页里 */
const RETURN_KEY = "geass:private-return";

type EntryState = Record<string, unknown> | null | undefined;

/** 站内地址: 路径 + 参数 + 锚点 */
function hrefOf(url: string | URL): string {
  const { pathname, search, hash } = new URL(url, location.href);
  return pathname + search + hash;
}

const entryState = () => history.state as EntryState;
const realOf = (state: EntryState) => (typeof state?.[REAL] === "string" ? state[REAL] : undefined);

/** 遮着时地址栏里显示的样子; 私密区以外的、本来就没有内容的原样返回 */
export function coveredHref(href: string): string {
  const url = new URL(href, "https://geass.invalid");
  if (url.pathname !== "/private" && !url.pathname.startsWith("/private/")) return href;
  if (!url.hash && [...url.searchParams.keys()].every((k) => HARMLESS.has(k))) return href;
  const kept = new URLSearchParams([...url.searchParams].filter(([k]) => HARMLESS.has(k))).toString();
  return kept ? `${url.pathname}?${kept}` : url.pathname;
}

/** 这次写进历史的地址与 state 应该是什么 */
function entryFor(state: EntryState, href: string): { state: EntryState; href: string } {
  const shown = useVeil.getState().revealed ? href : coveredHref(href);
  if (shown !== href) return { state: { ...state, [REAL]: href }, href: shown };
  const real = realOf(state);
  // 写的就是这一条遮过之后的地址 (刷新、后退回来时路由会原样再写一遍): 记着的留下
  if (!real || (real !== href && coveredHref(real) === href)) return { state, href };
  const rest = { ...state };
  delete rest[REAL];
  return { state: rest, href };
}

let installed = false;

/** 从现在起写进历史的私密区地址都按遮没遮着写。整页只装一次 */
export function installAddressCover(): void {
  if (installed) return;
  installed = true;
  for (const method of ["pushState", "replaceState"] as const) {
    const write = history[method].bind(history);
    history[method] = (state: EntryState, unused: string, url?: string | URL | null) => {
      if (url === undefined || url === null) return write(state, unused, url);
      const entry = entryFor(state, hrefOf(url));
      write(entry.state, unused, entry.href);
    };
  }
}

/** 当前这一条真正的地址 */
export function realAddress(): string {
  return realOf(entryState()) ?? hrefOf(location.href);
}

/** 遮没遮着变了之后, 把当前这一条重写一遍; 本来就是该有的样子就不写 */
export function rewriteAddress(): void {
  const state = entryState();
  const real = realAddress();
  const entry = entryFor(state, real);
  if (entry.href === hrefOf(location.href) && realOf(entry.state) === realOf(state)) return;
  history.replaceState(state, "", real);
}

/** 去登录之前: 返回登录后要回到的地址。私密区的不带内容, 真正的放在本标签页里, 回来时由 returnFromLogin 接上 */
export function leaveForLogin(): string {
  const real = realAddress();
  const shown = coveredHref(real);
  if (shown === real) return real;
  try {
    sessionStorage.setItem(RETURN_KEY, real);
  } catch {
    // 存不了: 登录后回不到搜的那个词比地址里带着它更糟
    return real;
  }
  return shown;
}

/** 回到私密区: 正是登录前那一页就把真正的地址接上。只用一次, 去了别处就作废 */
export function returnFromLogin(): void {
  let real: string | null = null;
  try {
    real = sessionStorage.getItem(RETURN_KEY);
    sessionStorage.removeItem(RETURN_KEY);
  } catch {
    return;
  }
  const here = hrefOf(location.href);
  if (!real || real === here || realOf(entryState()) || coveredHref(real) !== here) return;
  history.replaceState({ ...entryState(), [REAL]: real }, "", here);
}
