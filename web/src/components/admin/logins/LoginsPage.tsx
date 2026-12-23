"use client";

/**
 * 登录记录 —— 谁、什么时候、从哪台设备、成没成; 右边是现在锁着的账号与 IP, 可以提前解开。
 * ⭐ 条件在地址里 (?result= / ?user= / ?page=), 取值原样交给后端。用户名写错的不入库, 这里也就看不到, 页面上要说清。
 */
import { useSearchParams } from "next/navigation";
import { listAdminLogins } from "@/api/v2/generated/admin/admin";
import type { AdminLoginPage, ListAdminLoginsParams } from "@/api/v2/generated/model";
import { BlockSkeleton, SectionFailure, Seg } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { loginsHref, loginsQuery, type LoginsQuery } from "../adminPath";
import { useAdminVersion } from "../adminVersion";
import { Avatar } from "../Avatar";
import { Choice } from "../Choice";
import { formatCount, momentText } from "../format";
import { ClearFilters, Empty, Pager, PastLastPage } from "../ListParts";
import { OpenUserLink } from "../OpenWorkLink";
import grid from "../PageGrid.module.css";
import { PageHead, Panel } from "../Panel";
import { isRefusal, orRefusal } from "../refusal";
import table from "../Table.module.css";
import tag from "../TypeTag.module.css";
import { useReport } from "../useReport";
import { UNKNOWN_DEVICE } from "../users/accountText";
import { LockoutPanel } from "./LockoutPanel";
import s from "./Logins.module.css";

export function LoginsPage() {
  const query = loginsQuery(new URLSearchParams(useSearchParams()));
  const { data, loading, failed, reload } = useReport(() => orRefusal(listAdminLogins(query as unknown as ListAdminLoginsParams)), `${JSON.stringify(query)}#${useAdminVersion()}`);
  const page = data && !isRefusal(data) ? data : null;
  const refused = data && isRefusal(data) ? data : null;
  return (
    <>
      <PageHead title="登录记录" sub={page ? `留最近 ${page.retentionDays} 天的` : undefined} />
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <BlockSkeleton height={640} className={s.skeleton} />}
      {!failed && refused && (
        <Panel>
          <Empty title="没法按这个条件找">
            {refused.message}。<ClearFilters href={loginsHref({})} />
          </Empty>
        </Panel>
      )}
      {!failed && page && (
        <>
          <Filters page={page} query={query} />
          <div className={cn(grid.grid, loading && grid.busy)} aria-busy={loading}>
            <div className={grid.c8}>
              <Panel flush>
                {page.items.length > 0 ? <LoginsTable page={page} /> : <NoLogins page={page} query={query} />}
                {page.items.length > 0 && <Pager page={page} hrefOf={(n) => loginsHref({ ...query, page: n })} />}
              </Panel>
              <p className={s.note}>
                只记有这个账号的登录：用户名写错的不在内，IP 被锁着时从那里来的也不在内。账号被锁着时的失败，原因同样写成「密码错误」。
              </p>
            </div>
            <div className={cn(grid.c4, grid.stack)}>
              <LockoutPanel lockouts={page.lockouts} />
              <DevicePanel page={page} />
            </div>
          </div>
        </>
      )}
    </>
  );
}

function Filters({ page: { counts, accounts }, query }: { page: AdminLoginPage; query: LoginsQuery }) {
  const resultHref = (result?: "succeeded" | "failed") => loginsHref({ ...query, result, page: undefined });
  return (
    <div className={s.bar}>
      <Seg
        label="登录结果"
        value={query.result ?? "all"}
        items={[
          { key: "all", label: "全部", count: counts.all, href: resultHref() },
          { key: "succeeded", label: "成功", count: counts.succeeded, href: resultHref("succeeded") },
          { key: "failed", label: "失败", count: counts.failed, href: resultHref("failed") },
        ]}
      />
      <Choice
        label="账号"
        value={query.user ?? ""}
        options={[{ value: "", label: "所有账号" }, ...accounts.map((a) => ({ value: a.id, label: `${a.name} @${a.username}` }))]}
        hrefOf={(user) => loginsHref({ ...query, user, page: undefined })}
      />
    </div>
  );
}

function LoginsTable({ page }: { page: AdminLoginPage }) {
  return (
    <div className={table.scroll}>
      <table className={cn(table.table, table.flush, table.stack, s.logins)}>
        <thead>
          <tr>
            <th>账号</th>
            <th>结果</th>
            <th>设备</th>
            <th>IP</th>
            <th className={table.num}>时间</th>
          </tr>
        </thead>
        <tbody>
          {page.items.map((it) => (
            <tr key={it.id}>
              <td>
                <div className={s.who}>
                  <Avatar name={it.account?.name ?? "?"} url={it.account?.avatarUrl} />
                  <div>
                    <OpenUserLink userId={it.account?.id}>
                      <b>{it.account?.name ?? "已注销的账号"}</b>
                    </OpenUserLink>
                    {it.account && <small>@{it.account.username}</small>}
                  </div>
                </div>
              </td>
              <td>{it.succeeded ? <span className={tag.fine}>成功</span> : <span className={`${tag.tag} ${tag.bad}`}>失败：{it.reason || "没记下原因"}</span>}</td>
              <td>{it.device || <span className={table.dim}>{UNKNOWN_DEVICE}</span>}</td>
              <td className={s.mono}>{it.ip || "—"}</td>
              <td className={table.num}>
                <time dateTime={it.at}>{momentText(it.at)}</time>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function NoLogins({ page, query }: { page: AdminLoginPage; query: LoginsQuery }) {
  if (page.total > 0) return <PastLastPage page={page} hrefOf={(n) => loginsHref({ ...query, page: n })} />;
  if (query.result === "failed" && !query.user) return <Empty title="没有登录失败">最近 {page.retentionDays} 天都登上了。</Empty>;
  return (
    <Empty title="没有符合条件的记录">
      换一个账号试试，或者 <ClearFilters href={loginsHref({})} />
    </Empty>
  );
}

/** 用什么设备登录: 按登录成功的次数, 不随筛选变 */
function DevicePanel({ page: { devices, deviceDays } }: { page: AdminLoginPage }) {
  const most = Math.max(1, ...devices.map((d) => d.count));
  return (
    <Panel title="用什么设备登录" sub={`近 ${deviceDays} 天登录成功的次数`} className={s.panel}>
      {devices.length === 0 && <p className={s.note}>近 {deviceDays} 天没有人登录。</p>}
      <ul className={s.devices}>
        {devices.map((d) => (
          <li key={d.name}>
            <span title={d.name || UNKNOWN_DEVICE}>{d.name || UNKNOWN_DEVICE}</span>
            <i aria-hidden style={{ "--part": `${(d.count / most) * 100}%` } as React.CSSProperties} />
            <b>{formatCount(d.count)}</b>
          </li>
        ))}
      </ul>
    </Panel>
  );
}
