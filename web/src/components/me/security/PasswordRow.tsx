"use client";

/**
 * 改密码: 现在的密码 + 新密码。成功后全部设备都退出, 这台也是: 外壳带去登录页, 那里说一句 (见 LoginView), 用新密码登录好再回到这里。
 */
import { Key } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { changePassword } from "@/api/auth";
import { gateStyles } from "@/components/auth/GateWall";
import { useAccountForm } from "@/components/auth/useAccountForm";
import { useAccountRules } from "@/components/auth/useAccountRules";
import { Button } from "@/components/desk";
import { Notice, PasswordField } from "@/components/desk/form";
import type { Locale } from "@/i18n/config";
import { useAuthStore } from "@/store/authStore";
import { SecurityRow } from "./SecurityRow";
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
  const opener = useReturnFocus(open);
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
      {open && <PasswordForm username={username} onCancel={onClose} />}
    </SecurityRow>
  );
}

function PasswordForm({ username, onCancel }: { username: string; onCancel: () => void }) {
  const t = useTranslations("me.security");
  const auth = useTranslations("auth");
  const locale = useLocale() as Locale;
  const rules = useAccountRules();
  const { form, submit, busy, alert, errorsOf } = useAccountForm("changePassword");
  const change = submit(["currentPassword", "password"], async ({ currentPassword, password }) => {
    await changePassword({ currentPassword, newPassword: password }, locale, (result) => {
      // 从「现在换一个」来的地址里带着「打开就展开改密码」: 登录好回来时不要再展开
      window.history.replaceState(null, "", window.location.pathname);
      useAuthStore.getState().logout({ breached: result.passwordBreached });
    });
    return true;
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
