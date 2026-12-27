/**
 * 登录令牌: 从哪读、怎么续。
 *
 * ⭐⭐ 唯一的依据是 localStorage 里那一份 —— 同一个浏览器的所有标签页共用它; 各标签页内存里的 (authStore) 只是跟着它走。
 * ⚠️ 续期令牌用过一次就作废。拿旧的再续一次, 服务器会当成被盗, 吊销这个人【全部设备】的登录,
 *   所以整个浏览器同时只能有一次续期, 续到的新令牌也不能被别的标签页手里的旧令牌盖回去。
 */
import axios, { isAxiosError } from "axios";
import { AUTH_STORAGE_KEY } from "./authStorageKey";
import { apiConfig } from "./config";
import { ApiError, isApiErrorBody } from "./error";

interface StoredLogin {
  token?: string | null;
  refreshToken?: string | null;
}

function readStored(): { state?: StoredLogin } | null {
  if (typeof window === "undefined") return null;
  try {
    return JSON.parse(localStorage.getItem(AUTH_STORAGE_KEY) ?? "null");
  } catch {
    return null;
  }
}

export const storedToken = (): string | null => readStored()?.state?.token || null;
const storedRefreshToken = (): string | null => readStored()?.state?.refreshToken || null;

/** 这个浏览器现在有没有登录 (看存着的那一份, 不看这一页内存里的) */
export const hasStoredLogin = (): boolean => storedRefreshToken() !== null;

let onRenewed: (() => void) | null = null;

/** 存储里换上新令牌之后通知 authStore。⛔ 这里不直接 import 它 —— store → api → renewal 会成环 */
export function registerRenewed(fn: () => void) {
  onRenewed = fn;
}

/** 写回续到的令牌。used 已经不在存储里 (续期途中别的标签页退出了、换了人) 时不写: 写了就把退出的登录又带回来 */
function storeRenewed(used: string, token: string, refreshToken?: string | null) {
  const stored = readStored();
  if (stored?.state?.refreshToken !== used) return;
  stored.state.token = token;
  // 服务器没给新的续期令牌时保持原值
  if (refreshToken) stored.state.refreshToken = refreshToken;
  try {
    localStorage.setItem(AUTH_STORAGE_KEY, JSON.stringify(stored));
  } catch {
    // 存不下: 这次请求照常用新令牌
  }
  onRenewed?.();
}

const RENEWAL_LOCK = "geass-auth-refresh";

/**
 * 续期等多久。⚠️ 要比网关自己的时限长: 我们先放弃、服务器却换完了令牌, 手里这把就作废了, 下次再用会被当成被盗。
 * ⛔ 也不能不设: 一直没有回音时锁不放, 所有标签页都续不了。
 */
const RENEWAL_TIMEOUT_MS = 30_000;

/**
 * 整个浏览器同时只有一次续期。没有 Web Locks 的环境直接执行。
 *
 * ⭐ 换邮箱、改密也占着它 (到新的登录存好、或本机退出为止): 服务器一做完, 手里的旧令牌就全部作废, 别的标签页 (正在放视频的那个)
 *   这时不能拿旧的去续期; 等到做完, 有新的就直接用新的, 已经退出的不再续。占着它的那个请求自己要续期时传 holdsLock。
 */
export async function withCrossTabLock<T>(fn: () => Promise<T>): Promise<T> {
  const locks = window.navigator?.locks;
  return locks?.request ? locks.request(RENEWAL_LOCK, fn) : fn();
}

async function renew(oldToken: string | null): Promise<string | null> {
  // 等锁的时候别的标签页可能已经续过了
  const current = storedToken();
  if (current && oldToken && current !== oldToken) return current;
  const used = storedRefreshToken();
  if (!used) return null;

  const { data } = await axios.post(`${apiConfig.baseURL}/api/auth/refresh`, { refreshToken: used }, { timeout: RENEWAL_TIMEOUT_MS }).catch((e) => {
    // ⭐ 契约: 只有 401 才是「这次登录不再有效」。断网、超时、5xx 都不是 —— 登录留着, 只让这次请求失败
    if (isAxiosError(e) && e.response?.status === 401) return { data: null };
    throw isApiErrorBody(e.response?.data) ? new ApiError(e.response.data, e.response.status) : e;
  });
  // 被拒的是手里那一把; 这时存储里若已是别的标签页刚登录的, 用那一份
  if (!data) return storedRefreshToken() === used ? null : storedToken();
  if (!data.accessToken) throw new Error("续期的回答里没有令牌");
  storeRenewed(used, data.accessToken, data.refreshToken);
  return data.accessToken;
}

let inFlight: Promise<string | null> | null = null;

/**
 * 短令牌过期了, 换一把。同一页里同时来的共用一次。
 *
 * @param oldToken 被拒的那个请求带的短令牌; 存储里已经不是它 = 别处续过了, 直接用
 * @param holdsLock 发这个请求的人已经占着续期的锁 : 不再等锁, 否则就是等自己
 * @returns 新的短令牌; null = 这次登录不再有效, 该退出。没续成但不代表失效时抛出错误
 */
export async function renewAccessToken(oldToken: string | null, holdsLock = false): Promise<string | null> {
  const current = storedToken();
  if (current && oldToken && current !== oldToken) return current;
  if (holdsLock) return renew(oldToken);
  inFlight ??= withCrossTabLock(() => renew(oldToken)).finally(() => {
    inFlight = null;
  });
  return inFlight;
}
