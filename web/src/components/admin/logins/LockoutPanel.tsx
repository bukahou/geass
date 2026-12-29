"use client";

/**
 * 现在锁着的账号与 IP, 可以提前解开。什么算锁着、什么时候自动解开都是后端说的。
 * ⭐ 两种锁着时密码输对也登不上, 要写清各挡住谁: 账号锁着时本人也登不进来, IP 锁着时从那里谁都登不上。
 * ⛔ 对不上账号的用户名只给个数: 那里面常有人误填的密码。
 */
import { useState, type ReactNode } from "react";
import { Check } from "lucide-react";
import { releaseAdminAccountLockout, releaseAdminAddressLockout } from "@/api/v2/generated/admin/admin";
import type { AdminLockoutReleased, AdminLockouts } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { jstTime } from "@/components/me/format";
import { toast } from "@/store/toastStore";
import { formatCount } from "../format";
import { OpenUserLink } from "../OpenWorkLink";
import { Panel } from "../Panel";
import { isFailure, useWriting, writeOnce } from "../writeOnce";
import s from "./Logins.module.css";

export function LockoutPanel({ lockouts: { accounts, addresses, unknownNames } }: { lockouts: AdminLockouts }) {
  const busy = useWriting((st) => st.what) !== null;
  const [failure, setFailure] = useState<string | null>(null);
  const release = async (name: string, request: () => Promise<AdminLockoutReleased>) => {
    const result = await writeOnce(`lockout:${name}`, request);
    if (result === null) return;
    setFailure(isFailure(result) ? `没有解开：${result.failure}` : null);
    if (!isFailure(result)) toast(result.done.released ? `已解开 ${name}` : `${name} 已经自己解开了`);
  };
  const none = accounts.length + addresses.length === 0;
  const row = (key: string, name: ReactNode, failures: number, releasedAt: string | undefined, onRelease: () => void) => (
    <li key={key}>
      <div>
        <b>{name}</b>
        <small>
          输错 {formatCount(failures)} 次{releasedAt && `，大约 ${jstTime(releasedAt, "zh-CN")} 自动解开`}
        </small>
      </div>
      <Button size="sm" disabled={busy} onClick={onRelease}>
        解锁
      </Button>
    </li>
  );
  return (
    <Panel title="锁着的账号和 IP" className={s.panel}>
      {none ? (
        <p className={s.fine}>
          <Check aria-hidden />
          现在没有
        </p>
      ) : (
        <ul className={s.locks}>
          {accounts.map(({ account, failures, releasedAt }) =>
            row(account.id, <OpenUserLink userId={account.id}>{account.name}</OpenUserLink>, failures, releasedAt, () => release(account.name, () => releaseAdminAccountLockout(account.id))),
          )}
          {addresses.map(({ ip, failures, releasedAt }) => row(ip, <span className={s.mono}>{ip}</span>, failures, releasedAt, () => release(ip, () => releaseAdminAddressLockout(ip))))}
        </ul>
      )}
      {unknownNames > 0 && <p className={s.note}>另外有 {formatCount(unknownNames)} 个不存在的用户名也锁着。不显示写的是什么：有人会把密码填进用户名那一栏。</p>}
      {failure && (
        <p className={s.failure} role="alert">
          {failure}
        </p>
      )}
      <p className={s.note}>密码连续输错太多次会锁一阵子，这时密码输对也登不上：账号锁着，本人也登不进来；IP 锁着，从那里谁都登不上。已经登录着的不受影响。</p>
    </Panel>
  );
}
