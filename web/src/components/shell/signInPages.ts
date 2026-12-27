/**
 * 登录之前的几个页面 —— 地址只在这里定。它们之间来回走时带着 next (登录好之后要回到哪)。
 */
export const SIGN_IN_PAGES = { login: "/login", register: "/register", recovery: "/recovery", setup: "/setup" } as const;

export type SignInPage = keyof typeof SIGN_IN_PAGES;

const within = (pathname: string, page: string) => pathname === page || pathname.startsWith(`${page}/`);

/** 是不是登录相关的页面 (含第三方登录的回调): 登录好之后不回到这些页面 */
export const isSignInPage = (pathname: string): boolean => within(pathname, "/auth") || Object.values(SIGN_IN_PAGES).some((page) => within(pathname, page));

export function signInPageHref(page: SignInPage, next: string): string {
  return next && next !== "/" ? `${SIGN_IN_PAGES[page]}?next=${encodeURIComponent(next)}` : SIGN_IN_PAGES[page];
}
