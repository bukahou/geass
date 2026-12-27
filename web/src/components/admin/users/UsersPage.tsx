"use client";

/**
 * 用户 —— 有哪些账号、能看什么、登着几台设备、看过多少; 点一行打开这个人的侧板, 授权、封禁与重置密码在那里。右上角新建账号。
 * ⭐ 条件在地址里 (?filter= / ?page=), 取值原样交给后端; 数字与口径全部来自后端。
 */
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { listAdminAccounts, listAdminLogins } from "@/api/v2/generated/admin/admin";
import type { AdminAccountFilter, AdminAccountPage, ListAdminAccountsParams } from "@/api/v2/generated/model";
import { BlockSkeleton, SectionFailure, Seg } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { loginsHref, LOGINS_PATH, usersHref, usersQuery, type UsersQuery } from "../adminPath";
import { useAdminVersion } from "../adminVersion";
import { Avatar } from "../Avatar";
import { formatCount } from "../format";
import { ClearFilters, Empty, Pager, PastLastPage } from "../ListParts";
import { OpenUserLink } from "../OpenWorkLink";
import grid from "../PageGrid.module.css";
import { PageHead, Panel } from "../Panel";
import { isRefusal, orRefusal } from "../refusal";
import tag from "../TypeTag.module.css";
import { useReport } from "../useReport";
import { When } from "../When";
import { UNKNOWN_DEVICE } from "./accountText";
import { NewAccount } from "./NewAccount";
import { UsersTable } from "./UsersTable";
import s from "./Users.module.css";

const FILTERS: { key: AdminAccountFilter; label: string }[] = [
  { key: "all", label: "全部" },
  { key: "privileged", label: "有权限的" },
  { key: "blocked", label: "已封禁" },
];

export function UsersPage() {
  const query = usersQuery(new URLSearchParams(useSearchParams()));
  const { data, loading, failed, reload } = useReport(() => orRefusal(listAdminAccounts(query as unknown as ListAdminAccountsParams)), `${JSON.stringify(query)}#${useAdminVersion()}`);
  const page = data && !isRefusal(data) ? data : null;
  const refused = data && isRefusal(data) ? data : null;
  return (
    <>
      <PageHead
        title="用户"
        sub={page ? `${formatCount(page.counts.all)} 个账号，近 ${page.recentDays} 天有 ${formatCount(page.recentViewers)} 个看过东西` : undefined}
        right={
          <div className={s.tools}>
            {page && (
              <Seg
                label="列哪些账号"
                value={page.filter}
                items={FILTERS.map(({ key, label }) => ({ key, label, count: page.counts[key], href: usersHref({ filter: key === "all" ? undefined : key }) }))}
              />
            )}
            <NewAccount />
          </div>
        }
      />
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <BlockSkeleton height={640} className={s.skeleton} />}
      {!failed && refused && (
        <Panel>
          <Empty title="没法按这个条件找">
            {refused.message}。<ClearFilters href={usersHref({})} />
          </Empty>
        </Panel>
      )}
      {!failed && page && (
        <div className={cn(grid.grid, loading && grid.busy)} aria-busy={loading}>
          <Panel className={grid.c9} flush>
            {page.items.length > 0 ? <UsersTable page={page} /> : <NoUsers page={page} query={query} />}
            {page.items.length > 0 && page.pageCount > 1 && <Pager page={page} hrefOf={(n) => usersHref({ ...query, page: n })} />}
          </Panel>
          <RecentLogins className={cn(grid.c3, s.side)} />
        </div>
      )}
    </>
  );
}

function NoUsers({ page, query }: { page: AdminAccountPage; query: UsersQuery }) {
  if (page.total > 0) return <PastLastPage page={page} hrefOf={(n) => usersHref({ ...query, page: n })} />;
  if (page.filter === "blocked") return <Empty title="没有被封禁的账号">在账号的侧板里可以封禁。</Empty>;
  return <Empty title="没有符合条件的账号">换一个条件看看。</Empty>;
}

const RECENT_LOGINS = 5;

/** 最近几次登录, 与登录记录页同一个接口的第一页 */
function RecentLogins({ className }: { className: string }) {
  const { data, failed, reload } = useReport(() => listAdminLogins(), useAdminVersion());
  return (
    <Panel
      title="最近登录"
      className={className}
      right={
        <Link href={LOGINS_PATH} className={grid.more}>
          全部记录
        </Link>
      }
    >
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <BlockSkeleton height={260} />}
      {data?.items.length === 0 && <p className={s.note}>还没有登录记录。</p>}
      {data && data.items.length > 0 && (
        <ul className={s.logins}>
          {data.items.slice(0, RECENT_LOGINS).map((it) => (
            <li key={it.id}>
              <Avatar name={it.account?.name ?? "?"} url={it.account?.avatarUrl} />
              <div>
                <b>
                  <OpenUserLink userId={it.account?.id}>{it.account?.name ?? "已注销的账号"}</OpenUserLink>
                </b>
                <small>{it.device || UNKNOWN_DEVICE}</small>
              </div>
              {it.succeeded ? (
                <small>
                  <When at={it.at} now={data.generatedAt} />
                </small>
              ) : (
                <Link href={loginsHref({ result: "failed" })} className={`${tag.tag} ${tag.bad}`}>
                  失败
                </Link>
              )}
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}
