"use client";

/** 封禁 (点第二下才做) 与解除封禁。现在不能改时 (自己、有全部权限的、还是管理员) 整段不出现, 原因写在权限那一段。 */
import { useState } from "react";
import { updateUserStatus } from "@/api/v2/generated/admin/admin";
import type { AdminAccountDetail } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { toast } from "@/store/toastStore";
import { ConfirmButton } from "../ConfirmButton";
import { isFailure, useWriting, writeOnce } from "../writeOnce";
import { takesEffect } from "./accountText";
import s from "./Users.module.css";

export function AccountStatus({ detail: { account, statusAction, accessMinutes, revokesAtOnce } }: { detail: AdminAccountDetail }) {
  const busy = useWriting((st) => st.what) !== null;
  const [failure, setFailure] = useState<string | null>(null);
  if (statusAction === "none") return null;
  const ban = statusAction === "ban";
  const change = async () => {
    const result = await writeOnce(`status:${account.id}`, () => updateUserStatus(account.id, { status: ban ? "banned" : "active" }));
    if (result === null) return;
    setFailure(isFailure(result) ? `没有改成：${result.failure}` : null);
    if (!isFailure(result)) toast(ban ? `已封禁 ${account.name}` : `${account.name} 可以登录了`);
  };
  return (
    <>
      <h3>封禁</h3>
      <div className={s.ban}>
        <p>{ban ? `封禁后不能再登录，正在用的设备${takesEffect(revokesAtOnce, accessMinutes)}退出。` : "这个账号现在不能登录。解除以后要重新登录。"}</p>
        {ban ? (
          <ConfirmButton confirm="确定封禁" disabled={busy} onConfirm={change}>
            封禁账号
          </ConfirmButton>
        ) : (
          <Button size="sm" disabled={busy} onClick={change}>
            解除封禁
          </Button>
        )}
      </div>
      {failure && (
        <p className={s.failure} role="alert">
          {failure}
        </p>
      )}
    </>
  );
}
