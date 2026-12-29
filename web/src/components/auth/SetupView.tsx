"use client";

/**
 * 凭管理员给的设定码设密码: 新建的账号第一次设, 或管理员重置之后重设; 做完直接登录。
 *
 * ⭐ 登录名与码哪个不对, 后端分不开说, 所以说在表单最上面。
 * ⭐ 登录着的人也照样能用 (可能是替别的账号设), 做完就换成那个账号的登录。
 */
import { useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { acceptSetupCode } from "@/api/auth";
import { Button } from "@/components/desk";
import { Notice, PasswordField, TextField, TextLink } from "@/components/desk/form";
import { safeNext } from "@/components/shell/safeNext";
import { signInPageHref } from "@/components/shell/signInPages";
import type { Locale } from "@/i18n/config";
import { GatePage, PanelFoot } from "./GatePage";
import { gateStyles as s } from "./GateWall";
import { PasswordDonePanel } from "./PasswordDonePanel";
import { useAccountForm } from "./useAccountForm";
import { useAccountRules } from "./useAccountRules";
import { usePasswordDone } from "./usePasswordDone";

export function SetupView() {
  const t = useTranslations("auth");
  const locale = useLocale() as Locale;
  const next = safeNext(useSearchParams().get("next"));
  const rules = useAccountRules();
  const { form, submit, busy, failure, alert, errorsOf } = useAccountForm("setup", { focusOn: { invalid_code: "code" } });
  const { outcome, finish } = usePasswordDone(next);

  const setUp = submit(["identifier", "code", "password"], async ({ identifier, code, password }) =>
    finish(await acceptSetupCode({ username: identifier, code, newPassword: password }, locale)),
  );

  return (
    <GatePage
      crumb={t("setup.title")}
      headline={t(outcome ? "done.passwordSet" : "setup.headline")}
      hint={outcome ? t(outcome.signedIn ? "done.signedIn" : "done.signInAgain") : t("setup.hint")}
      announce={!!outcome}
    >
      {outcome ? (
        <PasswordDonePanel {...outcome} next={next} />
      ) : (
        <>
          <form ref={form} className={s.fields} onSubmit={setUp} noValidate>
            {alert && <Notice title={alert}>{failure?.reason === "invalid_code" && t("setup.codeHint")}</Notice>}
            <TextField name="identifier" label={t("fields.loginName")} autoComplete="username" errors={errorsOf("identifier")} tip={t("tips.loginName")} />
            <TextField name="code" look="setupCode" label={t("fields.setupCode")} autoComplete="off" errors={errorsOf("code")} tip={t("tips.setupCode")} />
            <PasswordField
              name="password"
              kind="new"
              label={t("fields.choosePassword")}
              errors={errorsOf("password")}
              tip={rules && t("tips.password", { min: rules.password.minLength })}
            />
            <Button type="submit" size="lg" block variant="pri" disabled={busy}>
              {t("setup.submit")}
            </Button>
          </form>
          <PanelFoot>
            <span>
              {t("setup.already")}
              <TextLink href={signInPageHref("login", next)}>{t("toLogin")}</TextLink>
            </span>
          </PanelFoot>
        </>
      )}
    </GatePage>
  );
}
