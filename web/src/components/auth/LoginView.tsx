"use client";

/**
 * 登录页: 左边为什么要登录、登录以后多的三样; 右边「使用 Google 账号登录」在最上面, 下面是用户名或邮箱 + 密码。
 *
 * ⭐ 先说清楚为什么要登录: 公开片库不用登录就能看、能听。
 * ⭐ 两种登录各是各的账号, 不互通: 用 Google 登录的账号没有密码。
 * ⭐ 已经登录的人打开也照样显示, 登录好就换成新的那一个。
 */
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Check } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { googleLoginURL, signInWithPassword } from "@/api/auth";
import { Button } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { Notice, PasswordField, TextField, TextLink } from "@/components/desk/form";
import { safeNext } from "@/components/shell/safeNext";
import { signInPageHref } from "@/components/shell/signInPages";
import type { Locale } from "@/i18n/config";
import { GatePage } from "./GatePage";
import { gateStyles as s } from "./GateWall";
import { GoogleButton } from "./GoogleButton";
import { startSession } from "./startSession";
import { useAccountForm } from "./useAccountForm";
import { useAccountRules } from "./useAccountRules";

const PERKS = ["resume", "follow", "collect"] as const;

export function LoginView() {
  const t = useTranslations("auth");
  const locale = useLocale() as Locale;
  const router = useRouter();
  const next = safeNext(useSearchParams().get("next"));
  const rules = useAccountRules();
  const { form, submit, busy, failure, alert, errorsOf } = useAccountForm("signIn", { focusOn: { invalid_credentials: "password" } });

  const signIn = submit(["identifier", "password"], async ({ identifier, password }) => {
    if (!startSession(await signInWithPassword({ username: identifier, password }, locale))) throw new Error("登录的回答里没有令牌");
    router.replace(next);
    return true;
  });

  return (
    <GatePage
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
      <GoogleButton href={googleLoginURL(next)}>{t("google")}</GoogleButton>
      <div className={s.or}>{t("orPassword")}</div>
      <form ref={form} className={s.fields} onSubmit={signIn} noValidate>
        {alert && <Notice title={alert}>{failure?.reason === "throttled" && t("signIn.lockedHint")}</Notice>}
        <TextField name="identifier" label={t("fields.identifier")} autoComplete="username" errors={errorsOf("identifier")} />
        <PasswordField name="password" label={t("fields.password")} kind="current" errors={errorsOf("password")} />
        {/* 没出错时最显眼的只有 Google 那一个 */}
        <Button type="submit" size="lg" block variant={alert ? "pri" : "glass"} disabled={busy}>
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
