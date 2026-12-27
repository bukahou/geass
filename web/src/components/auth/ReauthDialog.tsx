"use client";

/** 「先确认是你本人」的小窗: 再输一次密码 (没过时说在那一格下面, 可以接着试), 或再用第三方登录一次 */
import { useLocale, useTranslations } from "next-intl";
import { googleLoginURL, reauthenticate } from "@/api/auth";
import { ReauthMethod } from "@/api/v2/generated/model/reauthMethod";
import { Button } from "@/components/desk";
import { DialogActions, DialogCard } from "@/components/desk/DialogCard";
import { Notice, PasswordField } from "@/components/desk/form";
import type { Locale } from "@/i18n/config";
import { useAuthStore } from "@/store/authStore";
import { gateStyles as s } from "./GateWall";
import { GoogleButton } from "./GoogleButton";
import { leaveForReauth } from "./reauthTrip";
import { useAccountForm } from "./useAccountForm";

/** 小窗里怎么说。thirdParty: 只有做这件事的人可能用第三方登录时才给; next = 认证完回到哪 (本站路径) */
export interface ReauthWords {
  password: string;
  thirdParty?: { text: string; next: string };
}

interface ReauthDialogProps {
  words: ReauthWords;
  method: ReauthMethod;
  onAnswer: (confirmed: boolean) => void;
}

export function ReauthDialog({ words, method, onAnswer }: ReauthDialogProps) {
  const t = useTranslations("auth.reauth");
  const cancel = () => onAnswer(false);
  if (method === ReauthMethod.password || !words.thirdParty) return <PasswordDialog why={words.password} onAnswer={onAnswer} />;
  const { text, next } = words.thirdParty;
  return (
    <DialogCard title={t("title")} text={text} onClose={cancel}>
      <GoogleButton href={googleLoginURL(next)} onClick={() => leaveForReauth(next)}>
        {t("google")}
      </GoogleButton>
      <DialogActions>
        <Button size="sm" onClick={cancel}>
          {t("cancel")}
        </Button>
      </DialogActions>
    </DialogCard>
  );
}

function PasswordDialog({ why, onAnswer }: { why: string; onAnswer: (confirmed: boolean) => void }) {
  const t = useTranslations("auth");
  const locale = useLocale() as Locale;
  const username = useAuthStore((st) => st.user?.username);
  const { form, submit, busy, alert, errorsOf } = useAccountForm("reauth");
  const confirm = submit(["password"], async ({ password }) => {
    await reauthenticate({ password }, locale);
    onAnswer(true);
    return true;
  });
  return (
    <DialogCard title={t("reauth.title")} text={why} busy={busy} onClose={() => onAnswer(false)}>
      <form ref={form} onSubmit={confirm} noValidate>
        <div className={s.fields}>
          {alert && <Notice title={alert} />}
          <input type="text" autoComplete="username" value={username ?? ""} readOnly hidden />
          <PasswordField name="password" kind="current" label={t("fields.password")} errors={errorsOf("password")} autoFocus />
        </div>
        <DialogActions>
          <Button size="sm" onClick={() => onAnswer(false)} disabled={busy}>
            {t("reauth.cancel")}
          </Button>
          <Button size="sm" variant="pri" type="submit" disabled={busy}>
            {t("reauth.confirm")}
          </Button>
        </DialogActions>
      </form>
    </DialogCard>
  );
}
