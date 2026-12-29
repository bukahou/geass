"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import type { AuthResult } from "@/api/v2/generated/model";
import { startSession } from "./startSession";

export interface PasswordOutcome {
  /** 这台设备登录好了没有 */
  signedIn: boolean;
  /** 新密码在别处泄露过 */
  breached: boolean;
}

/**
 * 密码设好之后: 存下新的登录, 没有别的要说就直接去 next; 有的话停下来 (outcome, 由 PasswordDonePanel 说)。
 * finish 返回 true = 就要离开这一页了。
 */
export function usePasswordDone(next: string) {
  const router = useRouter();
  const [outcome, setOutcome] = useState<PasswordOutcome | null>(null);
  const finish = (result: { session?: AuthResult; passwordBreached: boolean }): boolean => {
    const signedIn = startSession(result.session);
    if (signedIn && !result.passwordBreached) {
      router.replace(next);
      return true;
    }
    setOutcome({ signedIn, breached: result.passwordBreached });
    return false;
  };
  return { outcome, finish };
}
