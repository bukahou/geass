"use client";

/**
 * 权限开关。点了先变, 没成再变回来并说明原因; 给「管理员」要点第二下 (对方从此能改所有人的权限), 登录久了还要先确认是本人。
 * ⭐ 每个开关能不能点由后端给 (editable), 不能点的原因是 protectedNote。
 */
import { useState } from "react";
import { grantUserPermission, revokeUserPermission } from "@/api/v2/generated/admin/admin";
import type { AdminAccountDetail, AdminPermissionSwitch } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { PERM_USER_MANAGE } from "@/components/shell/routes";
import { toast } from "@/store/toastStore";
import { isFailure, useWriting, writeOnce } from "../writeOnce";
import { useSheetReauth } from "./useAdminReauth";
import s from "./Users.module.css";

export function AccountPermissions({ detail }: { detail: AdminAccountDetail }) {
  const { account, permissions, protectedNote } = detail;
  const writing = useWriting((st) => st.what);
  // 要不要先认证由接口说: 现在只有给「管理员」要
  const { guard, dialog } = useSheetReauth("把别人设成「管理员」");
  // 先变的那一下: 跟着当时那份数据走, 重取到新的就不用了
  const [guess, setGuess] = useState<{ detail: AdminAccountDetail; key: string; granted: boolean } | null>(null);
  const [armed, setArmed] = useState<string | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const isOn = (p: AdminPermissionSwitch) => (guess?.detail === detail && guess.key === p.key ? guess.granted : p.granted);

  const change = async (p: AdminPermissionSwitch) => {
    const granted = !isOn(p);
    if (writing !== null) return;
    setArmed(null);
    await guard(async () => {
      setFailure(null);
      setGuess({ detail, key: p.key, granted });
      const result = await writeOnce(`perm:${account.id}`, () => (granted ? grantUserPermission(account.id, p.key) : revokeUserPermission(account.id, p.key))).catch((error) => {
        setGuess(null); // 要先认证: 还没给上, 开关先回到原来的样子
        throw error;
      });
      if (isFailure(result)) {
        setGuess(null);
        setFailure(`没有改成：${result.failure}`);
      } else if (result) toast(granted ? `${account.name} 现在有「${p.label}」权限` : `已收回 ${account.name} 的「${p.label}」权限`);
    });
  };

  return (
    <>
      <ul className={s.rows}>
        {permissions.map((p) => (
          <li key={p.key}>
            <div>
              <b>{p.label}</b>
              <small>{p.description}</small>
            </div>
            {armed === p.key ? (
              <Button size="sm" variant="danger" autoFocus onBlur={() => setArmed(null)} onClick={() => change(p)}>
                确定给予
              </Button>
            ) : (
              <button
                type="button"
                role="switch"
                aria-checked={isOn(p)}
                aria-label={p.label}
                aria-busy={writing !== null}
                className={s.switch}
                disabled={!p.editable}
                onClick={() => (p.key === PERM_USER_MANAGE && !isOn(p) ? setArmed(p.key) : change(p))}
              />
            )}
          </li>
        ))}
      </ul>
      {protectedNote && <p className={s.note}>{protectedNote}。</p>}
      {failure && (
        <p className={s.failure} role="alert">
          {failure}
        </p>
      )}
      {dialog}
    </>
  );
}
