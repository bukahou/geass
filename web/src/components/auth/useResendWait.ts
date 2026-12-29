"use client";

import { useEffect, useState } from "react";
import { ApiError } from "@/api/core/error";

/**
 * 发完一封, 同一个地址要等这么久才能再发。
 * ⚠️ 是身份内核缺省的间隔 (localaccount 的 Policy.Send.PerAddress.Cooldown), 规则接口没有给出来。
 *   后端说了别的 (429 的 Retry-After) 就用后端的。
 */
const RESEND_WAIT_SECONDS = 60;

/**
 * 发一封带验证码的信, 并数着多久之后能再发。
 *
 * @returns left 还剩几秒 (0 = 可以发了); send 发一封, 没成照样抛出
 */
export function useResendWait(): { left: number; send: (mail: () => Promise<unknown>, stillValid?: boolean) => Promise<void> } {
  const [until, setUntil] = useState(0);
  const [now, setNow] = useState(0);
  // 按时刻算: 标签页放到后台再回来也对
  const left = Math.max(0, Math.ceil((until - now) / 1000));
  const waiting = left > 0;
  useEffect(() => {
    if (!waiting) return;
    const timer = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(timer);
  }, [waiting]);

  const wait = (seconds: number) => {
    const at = Date.now();
    setNow(at);
    setUntil(at + seconds * 1000);
  };

  return {
    left,
    /** stillValid = 刚往同一个地址发过: 说「太频繁」时不算没成, 上一封里的码还能用 */
    send: async (mail, stillValid = false) => {
      try {
        await mail();
        wait(RESEND_WAIT_SECONDS);
      } catch (error) {
        const throttled = error instanceof ApiError && error.body.reason === "throttled";
        if (throttled) wait(error.retryAfterSeconds ?? RESEND_WAIT_SECONDS);
        if (!throttled || !stillValid) throw error;
      }
    },
  };
}
