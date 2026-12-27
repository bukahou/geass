"use client";

/**
 * 做敏感的事之前「先确认是你本人」。
 *
 * ⭐ 要不要确认由接口说了算 (403, reason = reauth_required), ⛔ 不靠前端计时: guard 先照常做, 接口说要先认证才弹小窗,
 *   通过之后把原来那件事再做一次, 页面上填过的不动。
 */
import { useState, type ReactNode } from "react";
import { ApiError } from "@/api/core/error";
import { ReauthDialog } from "./ReauthDialog";

/** 这个错误是不是「要先再认证一次」 */
export const needsReauth = (error: unknown): boolean => error instanceof ApiError && error.body.reason === "reauth_required";

interface Asking {
  why: string;
  answer: (confirmed: boolean) => void;
}

export function useReauth(): {
  /** 直接问 (已经知道要先认证时, 免得填完才问)。false = 取消了 */
  ask: (why: string) => Promise<boolean>;
  /** 做一件可能要先认证的事。false = 取消了, 没有做 */
  guard: (why: string, action: () => Promise<unknown>) => Promise<boolean>;
  /** 小窗, 放在页面里任何地方 */
  dialog: ReactNode;
} {
  const [asking, setAsking] = useState<Asking | null>(null);
  const ask = (why: string) =>
    new Promise<boolean>((answer) =>
      setAsking({
        why,
        answer: (confirmed) => {
          setAsking(null);
          answer(confirmed);
        },
      }),
    );
  const guard = async (why: string, action: () => Promise<unknown>) => {
    for (;;) {
      try {
        await action();
        return true;
      } catch (error) {
        if (!needsReauth(error)) throw error;
        if (!(await ask(why))) return false;
      }
    }
  };
  return { ask, guard, dialog: asking && <ReauthDialog why={asking.why} onAnswer={asking.answer} /> };
}
