"use client";

/**
 * 发给本人的三样: 登录名、设定码、在哪设。
 * ⛔ 设定码只在这里显示这一次: 不进地址、存储、日志, 离开这个画面就没有了, 忘了只能重新发。
 */
import { useState } from "react";
import type { AdminSetupCode } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { SIGN_IN_PAGES } from "@/components/shell/signInPages";
import { groupedCode, handoverText, validHours } from "./setupCode";
import s from "./Users.module.css";

export function SetupCodeCard({ setupCode }: { setupCode: AdminSetupCode }) {
  const [copied, setCopied] = useState<"done" | "failed" | null>(null);
  // 刚拿到时还剩多久; 之后不跟着变
  const [hours] = useState(() => validHours(setupCode.expiresAt, Date.now()));
  const page = window.location.origin + SIGN_IN_PAGES.setup;
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(handoverText(setupCode, page));
      setCopied("done");
    } catch {
      setCopied("failed");
    }
  };
  return (
    <>
      <div className={s.once}>
        <dl>
          <dt>登录名</dt>
          <dd>{setupCode.username}</dd>
          <dt>设定码</dt>
          <dd>
            <code>{groupedCode(setupCode.code)}</code>
          </dd>
          <dt>在哪设</dt>
          <dd>{page.replace(/^https?:\/\//, "")}</dd>
        </dl>
        <div className={s.live}>
          <i aria-hidden />
          {hours} 小时内有效，只能用一次
        </div>
        <div className={s.copy}>
          <Button size="sm" variant="pri" onClick={copy}>
            复制这三样
          </Button>
          <span role="status">{copied === "done" ? "复制好了" : copied === "failed" ? "没复制上，请自己选中上面的字复制" : ""}</span>
        </div>
      </div>
      <p className={s.note}>关掉以后就看不到这个码了，忘了只能重新发。</p>
    </>
  );
}
