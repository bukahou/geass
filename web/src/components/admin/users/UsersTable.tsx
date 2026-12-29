"use client";

/** 账号列表: 点一行打开这个人的侧板。窄屏变成一人一块。 */
import type { AdminAccount, AdminAccountPage } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { Avatar } from "../Avatar";
import { durationText, formatCount } from "../format";
import { OpenUserLink, useOpenUserHref, useRowLink } from "../OpenWorkLink";
import table from "../Table.module.css";
import tag from "../TypeTag.module.css";
import { When } from "../When";
import { loginMethodText, STATUS_NAME } from "./accountText";
import s from "./Users.module.css";

export function UsersTable({ page }: { page: AdminAccountPage }) {
  const open = useOpenUserHref();
  const rowLink = useRowLink();
  const none = <span className={table.dim}>—</span>;
  return (
    <div className={table.scroll}>
      <table className={cn(table.table, table.flush, table.stack, s.users)}>
        <thead>
          <tr>
            <th>账号</th>
            <th>权限</th>
            <th>登录方式</th>
            <th className={table.num}>登录中的设备</th>
            <th className={table.num}>观看时长</th>
            <th className={table.num}>最近观看</th>
            <th className={table.num}>最近登录</th>
            <th>状态</th>
          </tr>
        </thead>
        <tbody>
          {page.items.map((u) => (
            <tr key={u.id} className={table.linked} onClick={rowLink(open(u.id), { scroll: false })}>
              <td>
                <div className={s.who}>
                  <Avatar name={u.name} url={u.avatarUrl} />
                  <div>
                    <OpenUserLink userId={u.id}>
                      <b>
                        {u.name}
                        {u.self && "（你）"}
                      </b>
                    </OpenUserLink>
                    <small>@{u.username}</small>
                  </div>
                </div>
              </td>
              <td className={u.permissions.length === 0 ? table.wideOnly : undefined}>
                <PermissionTags account={u} />
              </td>
              <td data-label="登录">{u.passwordSet || u.providerName ? loginMethodText(u) : <span className={table.dim}>{loginMethodText(u)}</span>}</td>
              <td className={table.num} data-label="设备">
                {u.devices > 0 ? formatCount(u.devices) : <span className={table.dim}>0</span>}
              </td>
              <td className={table.num} data-label="观看">
                {u.watchedSeconds > 0 ? durationText(u.watchedSeconds) : none}
              </td>
              <td className={cn(table.num, table.wideOnly)}>{u.lastWatchedAt ? <When at={u.lastWatchedAt} now={page.generatedAt} /> : <span className={table.dim}>没看过</span>}</td>
              <td className={table.num} data-label="最近登录">
                {u.lastLoginAt ? <When at={u.lastLoginAt} now={page.generatedAt} /> : <span className={table.dim}>没登录过</span>}
              </td>
              <td className={u.status === "active" ? table.wideOnly : undefined}>{u.status === "active" ? <span className={tag.fine}>{STATUS_NAME.active}</span> : <span className={`${tag.tag} ${tag.bad}`}>{STATUS_NAME[u.status]}</span>}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function PermissionTags({ account: { permissions } }: { account: AdminAccount }) {
  if (permissions.length === 0) return <span className={table.dim}>—</span>;
  return (
    <span className={s.tags}>
      {permissions.map((p) => (
        <span key={p.key} className={tag.tag}>
          {p.label}
        </span>
      ))}
    </span>
  );
}
