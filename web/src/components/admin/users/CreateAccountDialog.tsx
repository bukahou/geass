"use client";

/**
 * 新建账号: 填用户名 (名字、邮箱可以不填) → 拿到设定码, 转交本人, 由本人自己设密码。
 * ⭐ 账号建好了、码没发出来时说清楚: 不用再建一次, 在这里重新发。
 */
import { useState } from "react";
import { useTranslations } from "next-intl";
import { ACCOUNT_TIMEOUT_MS } from "@/api/auth";
import { createAdminAccount, issueAdminSetupCode } from "@/api/v2/generated/admin/admin";
import type { AdminCreatedAccount } from "@/api/v2/generated/model";
import { gateStyles } from "@/components/auth/GateWall";
import { useAccountForm } from "@/components/auth/useAccountForm";
import { useAccountRules, usernameTipKey } from "@/components/auth/useAccountRules";
import { Button } from "@/components/desk";
import { DialogActions, DialogCard } from "@/components/desk/DialogCard";
import { CheckField, Notice, TextField } from "@/components/desk/form";
import { bumpAdminVersion } from "../adminVersion";
import { SetupCodeCard } from "./SetupCodeCard";

interface CreateAccountDialogProps {
  /** 做一件可能要先认证的事; false = 取消了, 没有做 */
  guard: (action: () => Promise<unknown>) => Promise<boolean>;
  onClose: () => void;
}

export function CreateAccountDialog({ guard, onClose }: CreateAccountDialogProps) {
  const [created, setCreated] = useState<AdminCreatedAccount | null>(null);
  if (!created) return <CreateForm guard={guard} onCreated={setCreated} onClose={onClose} />;
  if (!created.setupCode) return <WithoutCode guard={guard} userId={created.account.id} onIssued={(setupCode) => setCreated({ ...created, setupCode })} onClose={onClose} />;
  return (
    <DialogCard key="code" title="账号建好了" text="把下面三样发给本人，由本人自己设密码。" onClose={onClose}>
      <SetupCodeCard setupCode={created.setupCode} />
      <DialogActions>
        <Button size="sm" onClick={onClose}>
          好了
        </Button>
      </DialogActions>
    </DialogCard>
  );
}

function CreateForm({ guard, onCreated, onClose }: CreateAccountDialogProps & { onCreated: (created: AdminCreatedAccount) => void }) {
  const t = useTranslations("auth");
  const rules = useAccountRules();
  const { form, submit, busy, alert, errorsOf } = useAccountForm("createAccount");
  const [confirmed, setConfirmed] = useState(false);
  const create = submit(["username"], async ({ username, name, email }) => {
    await guard(async () => {
      const created = await createAdminAccount({ username, name: name || undefined, email: email || undefined, emailVerified: !!email && confirmed }, { timeout: ACCOUNT_TIMEOUT_MS });
      bumpAdminVersion();
      onCreated(created);
    });
  });
  return (
    <DialogCard key="form" title="新建账号" text="只管建账号，密码由本人自己设。" busy={busy} onClose={onClose}>
      <form ref={form} onSubmit={create} noValidate>
        <div className={gateStyles.fields}>
          {alert && <Notice title={alert} />}
          <TextField
            name="username"
            label={t("fields.username")}
            autoComplete="off"
            errors={errorsOf("username")}
            tip={rules && t(usernameTipKey(rules), { min: rules.username.minLength, max: rules.username.maxLength })}
            autoFocus
          />
          <TextField name="name" label="名字（可以不填）" autoComplete="off" errors={errorsOf("name")} tip="不填就显示用户名。" />
          <TextField name="email" type="email" label="邮箱（可以不填）" autoComplete="off" errors={errorsOf("email")} />
          <CheckField label="我确认过这是本人的邮箱" hint="勾了，本人才能用它登录和找回密码。" checked={confirmed} disabled={busy} onChange={setConfirmed} />
        </div>
        <DialogActions>
          <Button size="sm" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="sm" variant="pri" type="submit" disabled={busy}>
            建账号
          </Button>
        </DialogActions>
      </form>
    </DialogCard>
  );
}

function WithoutCode({ guard, userId, onIssued, onClose }: CreateAccountDialogProps & { userId: string; onIssued: (setupCode: NonNullable<AdminCreatedAccount["setupCode"]>) => void }) {
  const { run, busy, alert } = useAccountForm("createAccount");
  const issue = () => run(async () => void (await guard(async () => onIssued((await issueAdminSetupCode(userId, { suspectedCompromise: false }, { timeout: ACCOUNT_TIMEOUT_MS })).setupCode))));
  return (
    <DialogCard key="retry" title="账号建好了，码没发出来" text="账号已经在了，不用再建一次。重新发一个设定码，再转交本人。" busy={busy} onClose={onClose}>
      {alert && <Notice title={alert} />}
      <DialogActions>
        <Button size="sm" onClick={onClose} disabled={busy}>
          先不发
        </Button>
        <Button size="sm" variant="pri" onClick={() => void issue()} disabled={busy}>
          重新发
        </Button>
      </DialogActions>
    </DialogCard>
  );
}
