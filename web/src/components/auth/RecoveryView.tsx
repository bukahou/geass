"use client";

/**
 * 找回密码: 填邮箱 → 收信。之后两条路任选: 点信里的按钮 (到这一页, 只要填新密码), 或把信里的验证码填在这里。
 *
 * ⭐ 从链接进来时只显示表单, ⛔ 不自动提交、也不先去试一下: 邮箱会预先打开信里的链接, 一试就把它用掉了。
 * ⭐ 填邮箱之后永远说「如果有账号」: 后端不透露哪个邮箱有账号。
 * ⭐ 登录着的人也照样能用 (可能是替别的账号找回), 做完就换成那个账号的登录。
 */
import { useLayoutEffect, useState, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { completeRecovery, sendRecoveryMail } from "@/api/auth";
import { Button } from "@/components/desk";
import { Notice, PasswordField, TextField, TextLink } from "@/components/desk/form";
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
import { explainFailure, type AccountFailure } from "./failure";
import { takeRecoveryToken } from "./recoveryLink";
import { useAccountForm } from "./useAccountForm";
import { useAccountRules } from "./useAccountRules";
import { usePasswordDone } from "./usePasswordDone";
import { useResendWait } from "./useResendWait";

type Step = "email" | "code" | "link" | "deadLink";

const NOT_AN_EMAIL: AccountFailure = { field: "email", lines: [{ key: "failures.invalid_email" }] };

export function RecoveryView() {
  const t = useTranslations("auth");
  const locale = useLocale() as Locale;
  const next = safeNext(useSearchParams().get("next"));
  const rules = useAccountRules();
  const { form, submit, proceed, run, fail, busy, failure, alert, errorsOf } = useAccountForm("recovery");
  const { left, send } = useResendWait();
  const { outcome, finish } = usePasswordDone(next);
  const [step, setStep] = useState<Step>("email");
  const [email, setEmail] = useState("");
  // 从后面的画面回来填邮箱: 光标直接放进去 (刚打开这一页时不放, 免得手机一进来就弹键盘)
  const [returned, setReturned] = useState(false);
  const backToEmail = () => {
    fail(null);
    setReturned(true);
    setStep("email");
  };
  // ⛔ 链接里的随机串只留在这里, 不写进存储、不进日志
  const [link, setLink] = useState("");

  // 画出来之前就取走 (地址栏里不留); 这一页开着时又粘贴了一个链接, 也照样认
  useLayoutEffect(() => {
    const take = () => {
      const token = takeRecoveryToken();
      if (!token) return;
      setLink(token);
      setStep("link");
    };
    take();
    window.addEventListener("hashchange", take);
    return () => window.removeEventListener("hashchange", take);
  }, []);

  const toCode = (typed: string) => {
    setEmail(typed);
    setStep("code");
  };

  const sendMail = submit(["email"], async ({ email: typed }) => {
    // 不是邮箱的 (多半填成了用户名) 后端不会说, 照样回「受理了」
    if (!typed.includes("@")) return fail(NOT_AN_EMAIL);
    await send(() => sendRecoveryMail({ email: typed }, locale), typed === email);
    toCode(typed);
  });

  const resend = () =>
    run(async () => {
      await send(() => sendRecoveryMail({ email }, locale));
      toast(t("resend.sent"));
    });

  const completeByCode = submit(["code", "password"], async ({ code: typed, password }) => {
    const code = readEmailCode(typed);
    const problem = emailCodeProblem(code, rules);
    if (problem) return fail(problem);
    return finish(await completeRecovery({ email, code, newPassword: password }, locale));
  });

  const completeByLink = submit(["password"], async ({ password }) => {
    try {
      return finish(await completeRecovery({ link, newPassword: password }, locale));
    } catch (error) {
      if (explainFailure(error, "recovery").reason !== "invalid_code") throw error;
      setLink("");
      setStep("deadLink");
    }
  });

  const failed = alert && <Notice title={alert} />;
  const rule = rules && t("tips.password", { min: rules.password.minLength });
  const newPassword = (tip: ReactNode) => <PasswordField name="password" kind="new" label={t("fields.newPassword")} errors={errorsOf("password")} tip={tip} />;
  const change = (
    <Button type="submit" size="lg" block variant="pri" disabled={busy}>
      {t("recovery.submit")}
    </Button>
  );
  const page = (headline: string, hint: string, panel: ReactNode, announce = false) => (
    <GatePage crumb={t("recovery.title")} headline={headline} hint={hint} announce={announce}>
      {panel}
    </GatePage>
  );

  if (outcome) return page(t("done.passwordSet"), t(outcome.signedIn ? "done.signedIn" : "done.signInAgain"), <PasswordDonePanel {...outcome} next={next} />, true);

  switch (step) {
    case "link":
      return page(
        t("recovery.linkHeadline"),
        t("recovery.linkHint"),
        <form key="link" ref={form} className={s.fields} onSubmit={completeByLink} noValidate>
          {failed}
          {newPassword(rule)}
          {change}
        </form>,
      );
    case "deadLink":
      return page(
        t("recovery.deadHeadline"),
        t("recovery.deadHint"),
        <div className={s.fields}>
          <Button size="lg" block variant="pri" onClick={backToEmail}>
            {t("recovery.again")}
          </Button>
          <Button href={signInPageHref("login", next)} size="lg" block>
            {t("toLogin")}
          </Button>
        </div>,
        true,
      );
    case "code":
      return page(
        t("recovery.headline"),
        t("recovery.hint"),
        <>
          <PanelHead title={t("recovery.codeTitle")}>{t.rich("recovery.sent", { email, b: (words) => <b>{words}</b> })}</PanelHead>
          <form key="code" ref={form} className={s.fields} onSubmit={completeByCode} noValidate>
            {failed}
            {/* 密码管理器靠它知道这个密码是哪个账号的 */}
            <input type="text" autoComplete="username" value={email} readOnly hidden />
            <TextField name="code" look="digits" label={t("fields.code")} autoComplete="one-time-code" errors={errorsOf("code")} autoFocus />
            {newPassword(failure?.reason === "password_rejected" ? t("tips.codeStillValid") : rule)}
            {change}
            <div className={s.row}>
              <ResendHint left={left} onResend={resend} />
              <TextLink onClick={backToEmail}>{t("register.changeEmail")}</TextLink>
            </div>
          </form>
        </>,
      );
    case "email":
      return page(
        t("recovery.headline"),
        t("recovery.hint"),
        <>
          <PanelHead title={t("recovery.emailTitle")}>{t("recovery.googleNote")}</PanelHead>
          <form key="email" ref={form} className={s.fields} onSubmit={sendMail} noValidate>
            <SendCodeFailure alert={alert} failure={failure} onHaveCode={proceed(["email"], ({ email: typed }) => (typed.includes("@") ? toCode(typed) : fail(NOT_AN_EMAIL)))} />
            <TextField name="email" type="email" label={t("fields.email")} autoComplete="email" defaultValue={email} errors={errorsOf("email")} autoFocus={returned} />
            <Button type="submit" size="lg" block variant="pri" disabled={busy}>
              {t("recovery.send")}
            </Button>
          </form>
          <PanelFoot>
            <span>
              {t("recovery.remembered")}
              <TextLink href={signInPageHref("login", next)}>{t("toLogin")}</TextLink>
            </span>
          </PanelFoot>
        </>,
      );
  }
}
