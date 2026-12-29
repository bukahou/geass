"use client";

/**
 * 登录页: 左边为什么要登录、登录以后多的三样; 右边「使用 Google 账号登录」在最上面, 下面是用户名或邮箱 + 密码。
 *
 * ⭐ 先说清楚为什么要登录: 公开片库不用登录就能看、能听。
 * ⭐ 两种登录各是各的账号, 不互通: 用 Google 登录的账号没有密码。
 * ⭐ 刚改好密码退出来的, 先说一句为什么到了这里 (authStore 的 passwordChanged); 改密码没等到回答、登录又失效了的也说 (unansweredPasswordChange)。
 * ⭐ 已经登录的人不用再登录: 直接送走 (useLeaveSignedIn)。要换账号先退出。
 */
import { useSyncExternalStore } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Check } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { googleLoginURL, signInWithPassword } from "@/api/auth";
import { unansweredPasswordChange } from "@/api/core/unansweredPasswordChange";
import { Button } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { Notice, PasswordField, TextField, TextLink } from "@/components/desk/form";
import { safeNext } from "@/components/shell/safeNext";
import { signInPageHref } from "@/components/shell/signInPages";
import type { Locale } from "@/i18n/config";
import { useAuthStore } from "@/store/authStore";
import { GatePage } from "./GatePage";
import { gateStyles as s } from "./GateWall";
import { GoogleButton } from "./GoogleButton";
import { startSession } from "./startSession";
import { useAccountForm } from "./useAccountForm";
import { useAccountRules } from "./useAccountRules";
import { useLeaveSignedIn } from "./useLeaveSignedIn";

const neverChanges = () => () => {};
const mayHaveChangedPassword = () => unansweredPasswordChange() !== null;

const PERKS = ["resume", "follow", "collect"] as const;

export function LoginView() {
  const t = useTranslations("auth");
  const locale = useLocale() as Locale;
  const router = useRouter();
  const next = safeNext(useSearchParams().get("next"));
  const rules = useAccountRules();
  const { form, submit, busy, failure, alert, errorsOf } = useAccountForm("signIn", { focusOn: { invalid_credentials: "password" } });
  const leaving = useLeaveSignedIn(next, busy);
  const passwordChanged = useAuthStore((st) => st.passwordChanged);
  const mayHaveChanged = useSyncExternalStore(neverChanges, mayHaveChangedPassword, () => false);

  const signIn = submit(["identifier", "password"], async ({ identifier, password }) => {
    if (!startSession(await signInWithPassword({ username: identifier, password }, locale))) throw new Error("登录的回答里没有令牌");
    router.replace(next);
    return true;
  });

  return (
    <GatePage
      guestsOnly
      leaving={leaving}
      crumb={t("title")}
      headline={t("headline")}
      hint={
        <>
          {t("hint")}
          <span className={s.wideOnly}>{t("perksLead")}</span>
        </>
      }
      aside={
        <>
          <ul className={s.perks}>
            {PERKS.map((k) => (
              <li key={k}>
                <Check aria-hidden />
                <span>
                  <b>{t(`perks.${k}.title`)}</b>
                  {t(`perks.${k}.text`)}
                </span>
              </li>
            ))}
          </ul>
          <div className={s.acts}>
            <Link href={next} className={cn(s.btn, s.glass)}>
              {t("later")}
            </Link>
          </div>
        </>
      }
    >
      {passwordChanged && (
        <div className={s.arrival}>
          <Notice tone={passwordChanged.breached ? "warn" : "ok"} title={t("signIn.passwordChanged")}>
            {passwordChanged.breached && t("signIn.passwordBreached")}
          </Notice>
        </div>
      )}
      {!passwordChanged && mayHaveChanged && (
        <div className={s.arrival}>
          <Notice tone="warn" title={t("signIn.ended")}>
            {t("signIn.endedHint")}
          </Notice>
        </div>
      )}
      <GoogleButton href={googleLoginURL(next)}>{t("google")}</GoogleButton>
      <div className={s.or}>{t("orPassword")}</div>
      <form ref={form} className={s.fields} onSubmit={signIn} noValidate>
        {alert && <Notice title={alert}>{failure?.reason === "throttled" && t("signIn.lockedHint")}</Notice>}
        <TextField name="identifier" label={t("fields.identifier")} autoComplete="username" errors={errorsOf("identifier")} />
        <PasswordField name="password" label={t("fields.password")} kind="current" errors={errorsOf("password")} />
        <Button type="submit" size="lg" block variant="pri" disabled={busy}>
          {t("signIn.submit")}
        </Button>
        <div className={s.row}>
          <TextLink href={signInPageHref("recovery", next)}>{t("signIn.forgot")}</TextLink>
          {rules?.registrationOpen !== false && <TextLink href={signInPageHref("register", next)}>{t("signIn.register")}</TextLink>}
        </div>
      </form>
    </GatePage>
  );
}
