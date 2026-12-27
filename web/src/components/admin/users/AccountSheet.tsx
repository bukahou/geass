"use client";

/** 一个账号的侧板: 头部 · 四个数 · 密码 · 权限 · 登录中的设备 · 最近观看 · 封禁。能不能改、为什么不能, 都是后端说的, 这里只显示。 */
import { getAdminAccount } from "@/api/v2/generated/admin/admin";
import type { AdminAccountDetail } from "@/api/v2/generated/model";
import { BlockSkeleton } from "@/components/desk";
import { jstDay } from "@/components/me/format";
import { useAdminVersion } from "../adminVersion";
import { Avatar } from "../Avatar";
import { durationText, formatCount } from "../format";
import { isRefusal, orRefusal } from "../refusal";
import { SheetFailure, SheetMessage } from "../sheet/SheetMessage";
import sheet from "../sheet/Sheet.module.css";
import tag from "../TypeTag.module.css";
import { useReport } from "../useReport";
import { WatchFeed } from "../WatchFeed";
import { When } from "../When";
import { AccountDevices } from "./AccountDevices";
import { AccountPassword } from "./AccountPassword";
import { AccountPermissions } from "./AccountPermissions";
import { AccountStatus } from "./AccountStatus";
import { signInLine, STATUS_NAME } from "./accountText";
import s from "./Users.module.css";

export function LoadedAccount({ userId }: { userId: string }) {
  // 授权、封禁、退出设备之后重取, 新的到之前留着原来的
  const { data, failed, reload } = useReport(() => orRefusal(getAdminAccount(userId)), useAdminVersion());
  if (failed) return <SheetFailure onRetry={reload} />;
  if (!data) return <BlockSkeleton height={420} className={sheet.skeleton} />;
  if (isRefusal(data)) return <SheetMessage title={data.refused === "notFound" ? "没有这个账号" : "打不开这个账号"}>{data.refused === "notFound" ? "可能已经注销了，或者编号写错了。" : `${data.message}。`}</SheetMessage>;
  return <AccountDetails detail={data} />;
}

function AccountDetails({ detail }: { detail: AdminAccountDetail }) {
  const { account } = detail;
  return (
    <>
      <div className={sheet.head}>
        <Avatar name={account.name} url={account.avatarUrl} large />
        <div>
          <h2>
            {account.name}
            {account.self && "（你）"}
          </h2>
          <p>
            @{account.username} · {signInLine(account)} · {jstDay(detail.createdAt)} 注册
            {account.status !== "active" && <> <span className={`${tag.tag} ${tag.bad}`}>{STATUS_NAME[account.status]}</span></>}
          </p>
        </div>
      </div>
      <dl className={`${sheet.stats} ${s.stats}`}>
        <div>
          <dt>观看时长</dt>
          <dd>{account.watchedSeconds > 0 ? durationText(account.watchedSeconds) : "—"}</dd>
        </div>
        <div>
          <dt>看过</dt>
          <dd>{formatCount(detail.watchedWorks)}</dd>
        </div>
        <div>
          <dt>收藏</dt>
          <dd>{formatCount(detail.favorites)}</dd>
        </div>
        <div>
          <dt>最近登录</dt>
          <dd>{account.lastLoginAt ? <When at={account.lastLoginAt} now={detail.generatedAt} /> : "—"}</dd>
        </div>
      </dl>

      <h3>密码</h3>
      <AccountPassword account={account} />

      <h3>权限</h3>
      <AccountPermissions detail={detail} />

      <AccountDevices detail={detail} />

      <h3>最近观看</h3>
      {detail.recentWatches.length > 0 ? (
        <WatchFeed works={detail.recentWatches} now={detail.generatedAt} withUser={false} />
      ) : (
        <p className={s.note}>近 {detail.recentDays} 天没有观看。</p>
      )}

      <AccountStatus detail={detail} />
    </>
  );
}
