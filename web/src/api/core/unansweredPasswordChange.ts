/**
 * 改密码的请求发出去了, 还没等到说得清的回答 (断网、超时、服务端出错, 或等的时候刷新了页面)。
 *
 * ⭐ 为什么要记: 密码也许已经改好, 那样手里的登录也作废了。下一个请求被拒时, 本人只看到自己突然退出来 ——
 *   所以记着这件事, 带去登录页说清楚 (request.ts 的 handleTokenExpired、LoginView)。
 * ⭐ 放 sessionStorage: 只管改密码的这个标签页, 刷新之后还在。
 */
const KEY = "geass-password-change-unanswered";

/** 过了这么久就不算: 那时登录失效多半是别的原因 */
const COUNTS_FOR_MS = 60 * 60 * 1000;

interface Unanswered {
  at: number;
  /** 在哪一页改的 */
  page: string;
}

/** 就要发出去了 */
export function awaitPasswordChange() {
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ at: Date.now(), page: window.location.pathname } satisfies Unanswered));
  } catch {
    // 存储被禁用: 登录失效时照平常的走
  }
}

/** 有了说得清的回答, 或重新登录、自己退出了 */
export function forgetPasswordChange() {
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    // 见上
  }
}

/** 还没有回答的那一次是在哪一页改的; 没有就是 null */
export function unansweredPasswordChange(): string | null {
  try {
    const saved = JSON.parse(sessionStorage.getItem(KEY) ?? "null") as Unanswered | null;
    return saved && Date.now() - saved.at < COUNTS_FOR_MS ? saved.page : null;
  } catch {
    return null;
  }
}
