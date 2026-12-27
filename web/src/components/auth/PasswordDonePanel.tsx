"use client";

/**
 * 密码设好之后停下来说一句: 只在密码泄露过、或这台设备没登录上时出现, 平时直接回到要去的页面 (见 usePasswordDone)。
 * ⛔ 泄露没查成 (breachChecked 为 false) 时什么都不说: 既不提醒, 也不说「安全」。
 */
import { useTranslations } from "next-intl";
import { Button } from "@/components/desk";
import { Notice } from "@/components/desk/form";
import { CHANGE_PASSWORD_HREF } from "@/components/shell/routes";
import { signInPageHref } from "@/components/shell/signInPages";
import { gateStyles as s } from "./GateWall";
import type { PasswordOutcome } from "./usePasswordDone";

export function PasswordDonePanel({ signedIn, breached, next }: PasswordOutcome & { next: string }) {
  const t = useTranslations("auth");
  return (
    <div className={s.fields}>
      {breached && (
        <Notice tone="warn" title={t("done.breachedTitle")}>
          {t("done.breachedText")}
        </Notice>
      )}
      {signedIn ? (
        <>
          <Button href={CHANGE_PASSWORD_HREF} size="lg" block variant="pri">
            {t("done.change")}
          </Button>
          <Button href={next} size="lg" block>
            {t(next === "/" ? "done.laterHome" : "done.laterBack")}
          </Button>
        </>
      ) : (
        <Button href={signInPageHref("login", next)} size="lg" block variant="pri">
          {t("toLogin")}
        </Button>
      )}
    </div>
  );
}
