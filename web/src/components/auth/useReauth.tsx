"use client";

/**
 * 做敏感的事之前「先确认是你本人」。
 *
 * ⭐ 要不要确认由接口说了算 (403, reason = reauth_required), ⛔ 不靠前端计时: guard 先照常做, 接口说要先认证才弹小窗,
 *   通过之后把原来那件事再做一次, 页面上填过的不动。
 * ⭐ 用密码登录的再输一次密码; 用第三方登录的要离开这一页去那边走一圈, 回到 thirdParty.next, 由人接着做。
 */
import { useState, type ReactNode } from "react";
import { needsReauth, type ApiError } from "@/api/core/error";
import { ReauthMethod } from "@/api/v2/generated/model/reauthMethod";
import { ReauthDialog, type ReauthWords } from "./ReauthDialog";

interface Asking {
  words: ReauthWords;
  method: ReauthMethod;
  answer: (confirmed: boolean) => void;
}

export interface Reauth {
  /** 直接问 (已经知道要先认证时, 免得填完才问)。false = 取消了; 用第三方认证的不会有回答, 人已经离开了这一页 */
  ask: (words: ReauthWords, method: ReauthMethod) => Promise<boolean>;
  /** 做一件可能要先认证的事。false = 取消了, 没有做 */
  guard: (words: ReauthWords, action: () => Promise<unknown>) => Promise<boolean>;
  /** 小窗, 放在页面里任何地方 */
  dialog: ReactNode;
}

export function useReauth(): Reauth {
  const [asking, setAsking] = useState<Asking | null>(null);
  const ask: Reauth["ask"] = (words, method) =>
    new Promise((resolve) =>
      setAsking({
        words,
        method,
        answer: (confirmed) => {
          setAsking(null);
          resolve(confirmed);
        },
      }),
    );
  const guard: Reauth["guard"] = async (words, action) => {
    for (;;) {
      try {
        await action();
        return true;
      } catch (error) {
        if (!needsReauth(error)) throw error;
        const method = (error as ApiError).body.reauthMethod === ReauthMethod.third_party ? ReauthMethod.third_party : ReauthMethod.password;
        if (!(await ask(words, method))) return false;
      }
    }
  };
  return { ask, guard, dialog: asking && <ReauthDialog words={asking.words} method={asking.method} onAnswer={asking.answer} /> };
}
