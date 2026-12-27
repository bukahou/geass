"use client";

/**
 * 换邮箱 (没有邮箱时是加一个): 先确认是本人 → 填新邮箱 → 填新邮箱收到的验证码。成功后其他设备都退出, 这台换上新的登录。
 *
 * ⭐ 接口说已经要再认证的, 一点「换邮箱」就问, 免得填完才问; 之后每一步仍以接口的回答为准 (见 useReauth)。
 */
import { useState } from "react";
import { Mail } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { confirmEmailChange, sendEmailChangeCode } from "@/api/auth";
import type { MySignIn } from "@/api/v2/generated/model";
import { ResendHint } from "@/components/auth/ResendHint";
import { emailCodeProblem, readEmailCode } from "@/components/auth/emailCode";
import { gateStyles } from "@/components/auth/GateWall";
import { useAccountForm } from "@/components/auth/useAccountForm";
import { useAccountRules } from "@/components/auth/useAccountRules";
import { useReauth } from "@/components/auth/useReauth";
import { useResendWait } from "@/components/auth/useResendWait";
import { Badge, Button } from "@/components/desk";
import { Notice, TextField, TextLink } from "@/components/desk/form";
import type { Locale } from "@/i18n/config";
import { toast } from "@/store/toastStore";
import { SecurityRow } from "./SecurityRow";
import { useKeepSession } from "./useKeepSession";
import { useReturnFocus } from "./useReturnFocus";
import s from "./Security.module.css";

interface EmailRowProps {
  /** 现在验证过的邮箱 */
  email?: string;
  signIn: MySignIn;
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
  onChanged: (email: string) => void;
}

export function EmailRow({ email, signIn, open, onOpen, onClose, onChanged }: EmailRowProps) {
  const t = useTranslations("me.security");
  const me = useTranslations("me.profile");
  const auth = useTranslations("auth");
  const reauth = useReauth();
  // 打开页面时接口说的; 之后认证过一次就不再先问, 真过期了接口会说
  const [confirmed, setConfirmed] = useState(signIn.reauthValid);
  const opener = useReturnFocus(open);
  // 能换邮箱的都有密码, 用不到第三方那一份
  const why = { password: auth("reauth.changeEmail", { minutes: Math.round(signIn.reauthWindowSeconds / 60) }) };

  async function start() {
    onOpen();
    if (confirmed) return;
    if (await reauth.ask(why, signIn.reauthMethod)) setConfirmed(true);
    else onClose();
  }
  return (
    <SecurityRow
      icon={<Mail />}
      title={
        email ? (
          <>
            {email}
            <Badge tone="ok">{me("verified")}</Badge>
          </>
        ) : (
          t("email.none")
        )
      }
      hint={t(email ? "email.hint" : "email.noneHint")}
      action={
        signIn.canChangeEmail && (
          <Button size="sm" elementRef={opener} onClick={() => void start()}>
            {t(email ? "email.change" : "email.add")}
          </Button>
        )
      }
    >
      {open && (
        <>
          <EmailForm
            guard={(action) => reauth.guard(why, action)}
            onCancel={onClose}
            onDone={(changed) => {
              onChanged(changed);
              setConfirmed(true);
              onClose();
            }}
          />
          {reauth.dialog}
        </>
      )}
    </SecurityRow>
  );
}

interface EmailFormProps {
  /** 做一件可能要先认证的事; false = 取消了 */
  guard: (action: () => Promise<unknown>) => Promise<boolean>;
  onCancel: () => void;
  onDone: (email: string) => void;
}

function EmailForm({ guard, onCancel, onDone }: EmailFormProps) {
  const t = useTranslations("me.security");
  const keepSession = useKeepSession();
  const auth = useTranslations("auth");
  const locale = useLocale() as Locale;
  const rules = useAccountRules();
  const { form, submit, run, fail, busy, alert, errorsOf } = useAccountForm("changeEmail");
  const { left, send } = useResendWait();
  const [address, setAddress] = useState("");
  const [step, setStep] = useState<"address" | "code">("address");

  const sendCode = submit(["email"], async ({ email: typed }) => {
    if (!(await guard(() => send(() => sendEmailChangeCode({ email: typed }, locale), typed === address)))) return;
    setAddress(typed);
    setStep("code");
  });
  const resend = () =>
    run(async () => {
      if (await guard(() => send(() => sendEmailChangeCode({ email: address }, locale)))) toast(auth("resend.sent"));
    });
  const confirm = submit(["code"], async ({ code: typed }) => {
    const code = readEmailCode(typed);
    const problem = emailCodeProblem(code, rules);
    if (problem) return fail(problem);
    await guard(async () => {
      const changed = await confirmEmailChange({ code }, locale, (result) => {
        keepSession(result, t("email.changed"));
        return result.email;
      });
      onDone(changed);
    });
  });

  const failed = alert && <Notice title={alert} />;
  const cancel = (
    <Button size="sm" onClick={onCancel} disabled={busy}>
      {t("cancel")}
    </Button>
  );
  if (step === "address")
    return (
      <form key="address" ref={form} className={gateStyles.fields} onSubmit={sendCode} noValidate>
        {failed}
        <TextField name="email" type="email" label={t("email.new")} autoComplete="email" defaultValue={address} errors={errorsOf("email")} tip={t("email.tip")} autoFocus />
        <div className={s.buttons}>
          <Button size="sm" variant="pri" type="submit" disabled={busy}>
            {auth("register.send")}
          </Button>
          {cancel}
        </div>
      </form>
    );
  return (
    <form key="code" ref={form} className={gateStyles.fields} onSubmit={confirm} noValidate>
      {failed}
      <div className={gateStyles.sent}>
        <span>{auth.rich("register.sentTo", { email: address, b: (words) => <b>{words}</b> })}</span>
        <TextLink
          onClick={() => {
            fail(null);
            setStep("address");
          }}
        >
          {t("email.another")}
        </TextLink>
      </div>
      <TextField name="code" look="digits" label={auth("fields.code")} autoComplete="one-time-code" errors={errorsOf("code")} autoFocus />
      <ResendHint left={left} onResend={resend} />
      <div className={s.buttons}>
        <Button size="sm" variant="pri" type="submit" disabled={busy}>
          {t("email.submit")}
        </Button>
        {cancel}
      </div>
    </form>
  );
}
