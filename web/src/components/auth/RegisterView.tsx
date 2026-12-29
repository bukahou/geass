"use client";

/**
 * 注册, 两步: 用户名与邮箱 → 邮箱收到的验证码与密码; 做完直接登录。
 *
 * ⭐ 已经登录的人直接送走 (useLeaveSignedIn); 在这里注册好的照常走完, 密码泄露过的提醒看得到。
 * ⭐ 用户名、邮箱在第二步才发现不能用的 (这中间被别人占了), 回到第一步说在那一格下面。
 * ⭐ 邮箱已经有账号时后端照样说「发了」(不透露谁注册过), 改为写信告诉那个邮箱的主人 —— 这里分不出来, 也不去猜。
 */
import { useState, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { completeRegistration, googleLoginURL, sendRegistrationCode } from "@/api/auth";
import { Button } from "@/components/desk";
import { PasswordField, Notice, TextField, TextLink } from "@/components/desk/form";
import { safeNext } from "@/components/shell/safeNext";
import { signInPageHref } from "@/components/shell/signInPages";
import type { Locale } from "@/i18n/config";
import { toast } from "@/store/toastStore";
import { GatePage, PanelFoot, PanelHead } from "./GatePage";
import { gateStyles as s } from "./GateWall";
import { PasswordDonePanel } from "./PasswordDonePanel";
import { ResendHint } from "./ResendHint";
import { SendCodeFailure } from "./SendCodeFailure";
import { emailCodeProblem, readEmailCode } from "./emailCode";
import { explainFailure } from "./failure";
import { useAccountForm } from "./useAccountForm";
import { useAccountRules, usernameTipKey } from "./useAccountRules";
import { useLeaveSignedIn } from "./useLeaveSignedIn";
import { usePasswordDone } from "./usePasswordDone";
import { useResendWait } from "./useResendWait";

export function RegisterView() {
  const t = useTranslations("auth");
  const locale = useLocale() as Locale;
  const next = safeNext(useSearchParams().get("next"));
  const rules = useAccountRules();
  const { form, submit, proceed, run, fail, busy, failure, alert, errorsOf } = useAccountForm("register");
  const { left, send } = useResendWait();
  const { outcome, finish } = usePasswordDone(next);
  const leaving = useLeaveSignedIn(next, busy || outcome !== null);
  const [step, setStep] = useState<"identity" | "code">("identity");
  // 验证码发给了谁; 回到第一步时照样填着
  const [account, setAccount] = useState({ username: "", email: "" });
  const backToIdentity = () => {
    fail(null);
    setStep("identity");
  };

  const toCode = ({ username, email }: { username: string; email: string }) => {
    setAccount({ username, email });
    setStep("code");
  };

  const sendCode = submit(["username", "email"], async ({ username, email }) => {
    await send(() => sendRegistrationCode({ username, email }, locale), email === account.email);
    toCode({ username, email });
  });

  const resend = () =>
    run(async () => {
      await send(() => sendRegistrationCode(account, locale));
      toast(t("resend.sent"));
    });

  const complete = submit(["code", "password"], async ({ code: typed, password }) => {
    const code = readEmailCode(typed);
    const problem = emailCodeProblem(code, rules);
    if (problem) return fail(problem);
    try {
      return finish(await completeRegistration({ ...account, code, password }, locale));
    } catch (error) {
      const { field } = explainFailure(error, "register");
      if (field === "username" || field === "email") setStep("identity");
      throw error;
    }
  });

  const page = (headline: string, hint: string, panel: ReactNode, announce = false) => (
    <GatePage guestsOnly leaving={leaving} crumb={t("register.title")} headline={headline} hint={hint} announce={announce}>
      {panel}
    </GatePage>
  );

  if (outcome) return page(t("done.accountCreated"), t(outcome.signedIn ? "done.signedIn" : "done.signInAgain"), <PasswordDonePanel {...outcome} next={next} />, true);

  if (rules?.registrationOpen === false)
    return page(
      t("register.closedHeadline"),
      t("register.closedHint"),
      <div className={s.fields}>
        <Button href={signInPageHref("login", next)} size="lg" block variant="pri">
          {t("toLogin")}
        </Button>
        <Button href={next} size="lg" block>
          {t("later")}
        </Button>
      </div>,
    );

  if (step === "identity")
    return page(
      t("register.headline"),
      t("register.hint"),
      <>
        <PanelHead title={t("register.identityTitle")}>{t("register.step", { n: 1 })}</PanelHead>
        <form key="identity" ref={form} className={s.fields} onSubmit={sendCode} noValidate>
          <SendCodeFailure alert={alert} failure={failure} onHaveCode={proceed(["username", "email"], toCode)} />
          <TextField
            name="username"
            label={t("fields.username")}
            autoComplete="username"
            defaultValue={account.username}
            errors={errorsOf("username")}
            tip={rules && t(usernameTipKey(rules), { min: rules.username.minLength, max: rules.username.maxLength })}
          />
          {/* 从第二步回来 (要换邮箱) 时光标直接放在这里 */}
          <TextField
            name="email"
            type="email"
            label={t("fields.email")}
            autoComplete="email"
            defaultValue={account.email}
            errors={errorsOf("email")}
            tip={t("tips.email")}
            autoFocus={!!account.email}
          />
          <Button type="submit" size="lg" block variant="pri" disabled={busy}>
            {t("register.send")}
          </Button>
        </form>
        <PanelFoot>
          <span>
            {t("register.haveAccount")}
            <TextLink href={signInPageHref("login", next)}>{t("toLogin")}</TextLink>
          </span>
          <span>
            {t("register.noPassword")}
            <TextLink href={googleLoginURL(next)} external>
              {t("register.useGoogle")}
            </TextLink>
          </span>
        </PanelFoot>
      </>,
    );

  return page(
    t("register.headline"),
    t("register.hint"),
    <>
      <PanelHead title={t("register.codeTitle")}>{t("register.step", { n: 2 })}</PanelHead>
      <form key="code" ref={form} className={s.fields} onSubmit={complete} noValidate>
        {alert && <Notice title={alert} />}
        <div className={s.sent}>
          <span>{t.rich("register.sentTo", { email: account.email, b: (words) => <b>{words}</b> })}</span>
          <TextLink onClick={backToIdentity}>{t("register.changeEmail")}</TextLink>
        </div>
        {/* 密码管理器靠它知道这个密码是哪个账号的 */}
        <input type="text" autoComplete="username" value={account.username} readOnly hidden />
        <TextField name="code" look="digits" label={t("fields.code")} autoComplete="one-time-code" errors={errorsOf("code")} autoFocus />
        <ResendHint left={left} onResend={resend} />
        <PasswordField
          name="password"
          kind="new"
          label={t("fields.choosePassword")}
          errors={errorsOf("password")}
          tip={failure?.reason === "password_rejected" ? t("tips.codeStillValid") : rules && t("tips.password", { min: rules.password.minLength })}
        />
        <Button type="submit" size="lg" block variant="pri" disabled={busy}>
          {t("register.submit")}
        </Button>
      </form>
    </>,
  );
}
