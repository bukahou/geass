"use client";

/**
 * 改密码: 往自己验证过的邮箱要一个验证码 (确认是本人) → 填验证码与新密码。成功后全部设备都退出, 这台也是:
 * 外壳带去登录页, 那里说一句 (见 LoginView), 用新密码登录好再回到这里。
 *
 * ⭐ 邮箱没验证 (或没有) 的改不了, 先去下面那一行加 (验证) 一个。
 */
import { useState } from "react";
import { Key } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { changePassword, sendPasswordChangeCode } from "@/api/auth";
import { ResendHint } from "@/components/auth/ResendHint";
import { SendCodeFailure } from "@/components/auth/SendCodeFailure";
import { emailCodeProblem, readEmailCode } from "@/components/auth/emailCode";
import { gateStyles } from "@/components/auth/GateWall";
import { useAccountForm } from "@/components/auth/useAccountForm";
import { useAccountRules } from "@/components/auth/useAccountRules";
import { useResendWait } from "@/components/auth/useResendWait";
import { Button } from "@/components/desk";
import { Notice, PasswordField, TextField } from "@/components/desk/form";
import type { Locale } from "@/i18n/config";
import { useAuthStore } from "@/store/authStore";
import { toast } from "@/store/toastStore";
import type { MyEmail } from "./EmailRow";
import { SecurityRow } from "./SecurityRow";
import { useReturnFocus } from "./useReturnFocus";
import s from "./Security.module.css";

interface PasswordRowProps {
  username: string;
  email: MyEmail | null;
  allowed: boolean;
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
}

export function PasswordRow({ username, email, allowed, open, onOpen, onClose }: PasswordRowProps) {
  const t = useTranslations("me.security");
  const opener = useReturnFocus(open);
  return (
    <SecurityRow
      icon={<Key />}
      title={t("password.title")}
      hint={email?.verified ? t("password.hint", { username }) : t("password.needEmail")}
      action={
        allowed && (
          <Button size="sm" elementRef={opener} onClick={onOpen}>
            {t("password.change")}
          </Button>
        )
      }
    >
      {open && email && <PasswordForm username={username} address={email.address} onCancel={onClose} />}
    </SecurityRow>
  );
}

function PasswordForm({ username, address, onCancel }: { username: string; address: string; onCancel: () => void }) {
  const t = useTranslations("me.security");
  const auth = useTranslations("auth");
  const locale = useLocale() as Locale;
  const rules = useAccountRules();
  const { form, submit, proceed, run, fail, busy, failure, alert, errorsOf } = useAccountForm("changePassword");
  const { left, send } = useResendWait();
  const [sent, setSent] = useState(false);

  const sendCode = submit([], async () => {
    await send(() => sendPasswordChangeCode(locale));
    setSent(true);
  });
  const resend = () =>
    run(async () => {
      await send(() => sendPasswordChangeCode(locale));
      toast(auth("resend.sent"));
    });
  const change = submit(["code", "password"], async ({ code: typed, password }) => {
    const code = readEmailCode(typed);
    const problem = emailCodeProblem(code, rules);
    if (problem) return fail(problem);
    await changePassword({ code, newPassword: password }, locale, (result) => {
      // 从「现在换一个」来的地址里带着「打开就展开改密码」: 登录好回来时不要再展开
      window.history.replaceState(null, "", window.location.pathname);
      useAuthStore.getState().logout({ breached: result.passwordBreached });
    });
    return true;
  });

  const cancel = (
    <Button size="sm" onClick={onCancel} disabled={busy}>
      {t("cancel")}
    </Button>
  );
  if (!sent)
    return (
      <form key="send" ref={form} className={gateStyles.fields} onSubmit={sendCode} noValidate>
        <SendCodeFailure alert={alert} failure={failure} onHaveCode={proceed([], () => setSent(true))} />
        <span className={s.lead}>{t.rich("password.send", { email: address, b: (words) => <b>{words}</b> })}</span>
        <div className={s.buttons}>
          <Button size="sm" variant="pri" type="submit" disabled={busy}>
            {auth("register.send")}
          </Button>
          {cancel}
        </div>
      </form>
    );
  const rule = rules && auth("tips.password", { min: rules.password.minLength });
  return (
    <form key="code" ref={form} className={gateStyles.fields} onSubmit={change} noValidate>
      {alert && <Notice title={alert} />}
      {/* 密码管理器靠它知道这个密码是哪个账号的 */}
      <input type="text" autoComplete="username" value={username} readOnly hidden />
      <span className={s.lead}>{auth.rich("register.sentTo", { email: address, b: (words) => <b>{words}</b> })}</span>
      <TextField name="code" look="digits" label={auth("fields.code")} autoComplete="one-time-code" errors={errorsOf("code")} autoFocus />
      <PasswordField name="password" kind="new" label={auth("fields.newPassword")} errors={errorsOf("password")} tip={failure?.reason === "password_rejected" ? auth("tips.codeStillValid") : rule} />
      <ResendHint left={left} onResend={resend} />
      <span className={s.note}>{t("password.note")}</span>
      <div className={s.buttons}>
        <Button size="sm" variant="pri" type="submit" disabled={busy}>
          {t("password.change")}
        </Button>
        {cancel}
      </div>
    </form>
  );
}
