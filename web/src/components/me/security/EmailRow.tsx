"use client";

/**
 * 换邮箱 (没有邮箱时是加一个): 先确认是本人 → 填新邮箱 → 填新邮箱收到的验证码。成功后其他设备都退出, 这台换上新的登录。
 *
 * 邮箱还没验证的 (管理员建号时填的), 验证它也是这两步: 把原来的地址当新邮箱填好, 只是说法不同; 填错了的可以当场改。
 *
 * ⭐ 接口说已经要再认证的, 一点「换邮箱」就问, 免得填完才问; 之后每一步仍以接口的回答为准 (见 useReauth)。
 */
import { useState } from "react";
import { Mail } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { confirmEmailChange, sendEmailChangeCode } from "@/api/auth";
import type { MySignIn } from "@/api/v2/generated/model";
import { ResendHint } from "@/components/auth/ResendHint";
import { SendCodeFailure } from "@/components/auth/SendCodeFailure";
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

export interface MyEmail {
  address: string;
  /** 没验证的不能用来登录与找回 */
  verified: boolean;
}

interface EmailRowProps {
  /** null = 还没有邮箱 */
  email: MyEmail | null;
  signIn: MySignIn;
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
  /** 换好 (验证好) 了; 页面跟上之后才返回 */
  onChanged: (email: string) => Promise<unknown>;
}

export function EmailRow({ email, signIn, open, onOpen, onClose, onChanged }: EmailRowProps) {
  const t = useTranslations("me.security");
  const me = useTranslations("me.profile");
  const auth = useTranslations("auth");
  const reauth = useReauth();
  // 打开页面时接口说的; 之后认证过一次就不再先问, 真过期了接口会说
  const [confirmed, setConfirmed] = useState(signIn.reauthValid);
  const opener = useReturnFocus(open);
  const state = !email ? "none" : email.verified ? "verified" : "unverified";
  // 能换邮箱的都有密码, 用不到第三方那一份
  const why = { password: auth(state === "unverified" ? "reauth.verifyEmail" : "reauth.changeEmail", { minutes: Math.round(signIn.reauthWindowSeconds / 60) }) };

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
            {email.address}
            <Badge tone={email.verified ? "ok" : "danger"}>{me(email.verified ? "verified" : "unverified")}</Badge>
          </>
        ) : (
          t("email.none")
        )
      }
      hint={t(HINTS[state])}
      action={
        signIn.canChangeEmail && (
          <Button size="sm" elementRef={opener} onClick={() => void start()}>
            {t(ACTIONS[state])}
          </Button>
        )
      }
    >
      {open && (
        <>
          <EmailForm
            unverified={email && !email.verified ? email.address : ""}
            guard={(action) => reauth.guard(why, action)}
            onCancel={onClose}
            onDone={async (changed) => {
              await onChanged(changed);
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

const HINTS = { none: "email.noneHint", unverified: "email.unverifiedHint", verified: "email.hint" } as const;
const ACTIONS = { none: "email.add", unverified: "email.verify", verified: "email.change" } as const;

interface EmailFormProps {
  /** 要验证的是账号上已有的这个地址; 空 = 换一个或加一个 */
  unverified: string;
  /** 做一件可能要先认证的事; false = 取消了 */
  guard: (action: () => Promise<unknown>) => Promise<boolean>;
  onCancel: () => void;
  onDone: (email: string) => Promise<void>;
}

function EmailForm({ unverified, guard, onCancel, onDone }: EmailFormProps) {
  const t = useTranslations("me.security");
  const keepSession = useKeepSession();
  const auth = useTranslations("auth");
  const locale = useLocale() as Locale;
  const rules = useAccountRules();
  const { form, submit, proceed, run, fail, busy, failure, alert, errorsOf } = useAccountForm("changeEmail");
  const { left, send } = useResendWait();
  // 码发到了哪里; 还没发过是空的 (⛔ 不能先填成账号上那个地址: 那会被当成「刚往它发过」, 太频繁时直接去填一个没发出去的码)
  const [address, setAddress] = useState("");
  const [step, setStep] = useState<"address" | "code">("address");
  // 填的就是账号上那个地址: 是验证它, 不是换
  const verifying = address !== "" && address === unverified;

  const toCode = (typed: string) => {
    setAddress(typed);
    setStep("code");
  };

  const sendCode = submit(["email"], async ({ email: typed }) => {
    if (!(await guard(() => send(() => sendEmailChangeCode({ email: typed }, locale), typed === address)))) return;
    toCode(typed);
  });
  const resend = () =>
    run(async () => {
      if (await guard(() => send(() => sendEmailChangeCode({ email: address }, locale)))) toast(auth("resend.sent"));
    });
  const confirm = submit(["code"], async ({ code: typed }) => {
    const code = readEmailCode(typed);
    const problem = emailCodeProblem(code, rules);
    if (problem) return fail(problem);
    let changed = "";
    const confirmed = await guard(async () => {
      changed = await confirmEmailChange({ code }, locale, (result) => {
        keepSession(result, t(verifying ? "email.verified" : "email.changed"));
        return result.email;
      });
    });
    // 在 guard 外面: 已经换好了, 之后的都不该再去认证、再交一次验证码
    if (confirmed) await onDone(changed);
  });

  const cancel = (
    <Button size="sm" onClick={onCancel} disabled={busy}>
      {t("cancel")}
    </Button>
  );
  if (step === "address")
    return (
      <form key="address" ref={form} className={gateStyles.fields} onSubmit={sendCode} noValidate>
        <SendCodeFailure alert={alert} failure={failure} onHaveCode={proceed(["email"], ({ email: typed }) => toCode(typed))} />
        <TextField name="email" type="email" label={unverified ? auth("fields.email") : t("email.new")} autoComplete="email" defaultValue={address || unverified} errors={errorsOf("email")} tip={t(unverified ? "email.verifyTip" : "email.tip")} autoFocus />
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
      {alert && <Notice title={alert} />}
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
          {t(verifying ? "email.verifySubmit" : "email.submit")}
        </Button>
        {cancel}
      </div>
    </form>
  );
}
