"use client";

/**
 * 登录中的设备。退出一台以后它就续不了期, 但手里的凭证要到期才失效 —— 写「最多几分钟后退出」, ⛔ 不写成已经退出了。
 * 全部退出由后端说是不是立刻生效。
 */
import { useState } from "react";
import { revokeAdminAccountSession, revokeAdminAccountSessions } from "@/api/v2/generated/admin/admin";
import type { AdminAccountDetail, AdminDevice } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { jstDay } from "@/components/me/format";
import { toast } from "@/store/toastStore";
import { ConfirmButton } from "../ConfirmButton";
import { formatCount } from "../format";
import sheet from "../sheet/Sheet.module.css";
import tag from "../TypeTag.module.css";
import { When } from "../When";
import { isFailure, useWriting, writeOnce, type WriteResult } from "../writeOnce";
import { deviceLeavingText, takesEffect, UNKNOWN_DEVICE } from "./accountText";
import s from "./Users.module.css";

export function AccountDevices({ detail }: { detail: AdminAccountDetail }) {
  const { account, devices, canRevokeAll, accessMinutes, revokesAtOnce } = detail;
  const writing = useWriting((st) => st.what);
  const [failure, setFailure] = useState<string | null>(null);
  const finish = <T,>(result: WriteResult<T>, say: (done: T) => string) => {
    if (result === null) return;
    setFailure(isFailure(result) ? `没有退出：${result.failure}` : null);
    if (!isFailure(result)) toast(say(result.done));
  };
  const revoke = async (d: AdminDevice) =>
    finish(await writeOnce(`device:${d.sessionId}`, () => revokeAdminAccountSession(account.id, d.sessionId)), (r) => deviceLeavingText(d.name, r.accessMinutes));
  const revokeAll = async () =>
    finish(await writeOnce("device:all", () => revokeAdminAccountSessions(account.id)), (r) => `${formatCount(r.revoked)} 台设备${r.atOnce ? "都已退出" : `最多 ${r.accessMinutes} 分钟后退出`}`);

  return (
    <>
      <div className={sheet.heading}>
        <h3>登录中的设备</h3>
        {devices.length > 0 && canRevokeAll && (
          <ConfirmButton confirm={`确定退出全部 ${devices.length} 台`} disabled={writing !== null} onConfirm={revokeAll}>
            全部退出
          </ConfirmButton>
        )}
      </div>
      {devices.length === 0 && <p className={s.note}>没有登录中的设备。</p>}
      <ul className={s.rows}>
        {devices.map((d) => (
          <li key={d.sessionId}>
            <div>
              <b>{d.name || UNKNOWN_DEVICE}</b>
              <small>
                <When at={d.lastActiveAt} now={detail.generatedAt} /> 用过，{jstDay(d.createdAt)} 登录
              </small>
            </div>
            {d.current ? (
              <span className={tag.tag}>就是这一台</span>
            ) : (
              <Button size="sm" disabled={writing !== null} onClick={() => revoke(d)}>
                退出
              </Button>
            )}
          </li>
        ))}
      </ul>
      {devices.length > 0 && (
        <p className={s.note}>
          退出一台后，它最多 {accessMinutes} 分钟就用不了了{canRevokeAll && `；全部退出${takesEffect(revokesAtOnce, accessMinutes)}生效`}。
        </p>
      )}
      {failure && (
        <p className={s.failure} role="alert">
          {failure}
        </p>
      )}
    </>
  );
}
