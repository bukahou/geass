"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { loginHref } from "./routes";
import { safeNext } from "./safeNext";
import { isSignInPage } from "./signInPages";

/** 外壳上「登录」的地址: 登录完回到这一页; 已经在注册、找回这些页面上时, 沿用它们要回到的地方。⚠️ 要包在 Suspense 里 */
export function useLoginHref(): string {
  const pathname = usePathname();
  const next = useSearchParams().get("next");
  return loginHref(isSignInPage(pathname) ? safeNext(next) : pathname);
}
