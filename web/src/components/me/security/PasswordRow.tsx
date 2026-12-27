"use client";

/**
 * 改密码: 现在的密码 + 新密码。成功后其他设备都退出, 这台换上新的登录。
 * ⭐ 新密码在别处泄露过: 照样改好了, 但停下来提醒换一个。没查成时什么都不说。
 */
import { useState } from "react";
import { Key } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { changePassword } from "@/api/auth";
import { gateStyles } from "@/components/auth/GateWall";
import { useAccountForm } from "@/components/auth/useAccountForm";
import { useAccountRules } from "@/components/auth/useAccountRules";
import { Button } from "@/components/desk";
import { Notice, PasswordField } from "@/components/desk/form";
import type { Locale } from "@/i18n/config";
import { SecurityRow } from "./SecurityRow";
import { useKeepSession } from "./useKeepSession";
import { useReturnFocus } from "./useReturnFocus";
import s from "./Security.module.css";

interface PasswordRowProps {
  username: string;
  signInByEmail: boolean;
  allowed: boolean;
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
}

export function PasswordRow({ username, signInByEmail, allowed, open, onOpen, onClose }: PasswordRowProps) {
  const t = useTranslations("me.security");
  const auth = useTranslations("auth");
  const [breached, setBreached] = useState(false);
  const opener = useReturnFocus(open);
  const done = (leaked: boolean) => {
    setBreached(leaked);
    if (!leaked) onClose();
  };
  return (
    <SecurityRow
      icon={<Key />}
      title={t("password.title")}
      hint={t(signInByEmail ? "password.hint" : "password.hintNoEmail", { username })}
      action={
        allowed && (
          <Button size="sm" elementRef={opener} onClick={onOpen}>
            {t("password.change")}
          </Button>
        )
      }
    >
      {open &&
        (breached ? (
          <>
            <Notice tone="warn" title={auth("done.breachedTitle")}>
              {auth("done.breachedText")}
            </Notice>
            <div className={s.buttons}>
              <Button size="sm" variant="pri" onClick={() => setBreached(false)}>
                {auth("done.change")}
              </Button>
              <Button size="sm" onClick={() => done(false)}>
                {t("later")}
              </Button>
            </div>
          </>
        ) : (
          <PasswordForm username={username} onCancel={onClose} onDone={done} />
        ))}
    </SecurityRow>
  );
}

function PasswordForm({ username, onCancel, onDone }: { username: string; onCancel: () => void; onDone: (breached: boolean) => void }) {
  const t = useTranslations("me.security");
  const keepSession = useKeepSession();
  const auth = useTranslations("auth");
  const locale = useLocale() as Locale;
  const rules = useAccountRules();
  const { form, submit, busy, alert, errorsOf } = useAccountForm("changePassword");
  const change = submit(["currentPassword", "password"], async ({ currentPassword, password }) => {
    const breached = await changePassword({ currentPassword, newPassword: password }, locale, (result) => {
      keepSession(result, t("password.changed"));
      return result.passwordBreached;
    });
    onDone(breached);
  });
  return (
    <form ref={form} className={gateStyles.fields} onSubmit={change} noValidate>
      {alert && <Notice title={alert} />}
      {/* 密码管理器靠它知道这个密码是哪个账号的 */}
      <input type="text" autoComplete="username" value={username} readOnly hidden />
      <PasswordField name="currentPassword" kind="current" label={auth("fields.currentPassword")} errors={errorsOf("currentPassword")} autoFocus />
      <PasswordField name="password" kind="new" label={auth("fields.newPassword")} errors={errorsOf("password")} tip={rules && auth("tips.password", { min: rules.password.minLength })} />
      <span className={s.note}>{t("password.note")}</span>
      <div className={s.buttons}>
        <Button size="sm" variant="pri" type="submit" disabled={busy}>
          {t("password.change")}
        </Button>
        <Button size="sm" onClick={onCancel} disabled={busy}>
          {t("cancel")}
        </Button>
      </div>
    </form>
  );
}
