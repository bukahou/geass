"use client";

/**
 * 侧板的「密码」一段: 发设定码 (设过密码的就是重置), 由本人自己设新密码。
 * ⭐ 能不能发、为什么不能, 都是后端说的 (canIssueSetupCode / setupCodeNote)。
 * ⭐ 不要点第二下: 先要确认是本人; 勾了「怀疑密码被别人知道了」会马上作废旧密码, 后果写在按钮上。
 */
import { useState } from "react";
import { ACCOUNT_TIMEOUT_MS } from "@/api/auth";
import { issueAdminSetupCode } from "@/api/v2/generated/admin/admin";
import type { AdminAccount, AdminSetupCode } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { CheckField } from "@/components/desk/form";
import { toast } from "@/store/toastStore";
import { formatCount } from "../format";
import { isFailure, useWriting, writeOnce } from "../writeOnce";
import { SetupCodeCard } from "./SetupCodeCard";
import { useSheetReauth } from "./useAdminReauth";
import s from "./Users.module.css";

export function AccountPassword({ account }: { account: AdminAccount }) {
  const { id, devices, passwordSet, canIssueSetupCode, setupCodeNote } = account;
  const busy = useWriting((st) => st.what) !== null;
  const { guard, dialog } = useSheetReauth(passwordSet ? "重置密码" : "发设定码");
  const [suspected, setSuspected] = useState(false);
  const [issued, setIssued] = useState<AdminSetupCode | null>(null);
  const [failure, setFailure] = useState<string | null>(null);

  if (issued) return <SetupCodeCard setupCode={issued} />;
  if (!canIssueSetupCode) return <p className={s.lead}>{setupCodeNote}。</p>;

  const issue = () =>
    guard(async () => {
      setFailure(null);
      const result = await writeOnce(`setup:${id}`, () => issueAdminSetupCode(id, { suspectedCompromise: passwordSet && suspected }, { timeout: ACCOUNT_TIMEOUT_MS }));
      if (result === null) return;
      if (isFailure(result)) return setFailure(`没有发出来：${result.failure}`);
      const { setupCode, revoked } = result.done;
      setIssued(setupCode);
      if (revoked && revoked.revoked > 0) toast(`旧密码作废了，${formatCount(revoked.revoked)} 台设备${revoked.atOnce ? "都已退出" : `最多 ${revoked.accessMinutes} 分钟后退出`}`);
    });
  const leaving = devices > 0 ? `${formatCount(devices)} 台设备` : "";
  return (
    <div className={s.password}>
      {passwordSet ? (
        <>
          <p>给本人一个设定码，由本人自己设新密码。{!suspected && "旧密码在设好新的之前还能用。"}</p>
          <CheckField label="怀疑密码被别人知道了" hint={leaving ? `旧密码马上作废，登着的 ${leaving}都会退出。` : "旧密码马上作废。"} checked={suspected} disabled={busy} onChange={setSuspected} />
        </>
      ) : (
        <p>还没设过密码，现在登录不了。之前的设定码没用掉的话，重新发会让它作废。</p>
      )}
      <div>
        <Button size="sm" variant={suspected ? "danger" : "glass"} disabled={busy} onClick={() => void issue()}>
          {!passwordSet ? "重新发设定码" : !suspected ? "重置密码" : leaving ? `作废旧密码，退出 ${leaving}` : "作废旧密码，重置"}
        </Button>
      </div>
      {failure && (
        <p className={s.failure} role="alert">
          {failure}
        </p>
      )}
      {dialog}
    </div>
  );
}
