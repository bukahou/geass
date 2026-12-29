"use client";

/** 需要处理: 画质上没处理的、每项资料缺多少 (都带按类型的数量), 点进去就是那些作品; 下面是近期登录失败的次数与现在锁着的, 有信没寄出时再加一条。 */
import Link from "next/link";
import { Check, ChevronRight, MailX, ShieldAlert } from "lucide-react";
import type { AdminFailedLogins, AdminMailFailures, AdminMetadataGap, AdminQualityTodo, AdminTypeCount } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { loginsHref, LOGINS_PATH, opsHref, qualityHref, worksHref } from "../adminPath";
import { adminTypeName, formatCount } from "../format";
import { FIELD_NAME } from "../metadataFields";
import { Panel } from "../Panel";
import s from "./Overview.module.css";

interface Props {
  quality: AdminQualityTodo;
  gaps: AdminMetadataGap[];
  failedLogins: AdminFailedLogins;
  /** 没有 = 都寄出了, 或这个环境不发信 */
  mailFailures?: AdminMailFailures;
  className?: string;
}

export function TodoPanel({ quality, gaps, failedLogins, mailFailures, className }: Props) {
  return (
    <Panel title="需要处理" sub="点进去就是那些作品" className={className}>
      <ul className={s.todo}>
        <Todo label="可能少了一截" {...quality.short} href={qualityHref({ state: "short" })} none="没有" />
        <Todo label="画质偏低" {...quality.low} href={qualityHref({})} none="都处理过了" />
        {gaps.map((g) => (
          <Todo key={g.field} label={`没有${FIELD_NAME[g.field]}`} total={g.total} byType={g.byType} href={worksHref({ scope: "all", missing: g.field })} none="都填了" />
        ))}
      </ul>
      <LoginLine {...failedLogins} />
      {mailFailures && <MailLine {...mailFailures} />}
    </Panel>
  );
}

/** 只记有这个账号的登录: 用户名写错的不在内。锁着的也一起说, 点进去能提前解开 */
function LoginLine({ windowDays, count, lockedAccounts, lockedAddresses }: AdminFailedLogins) {
  const locked = [lockedAccounts > 0 && `${formatCount(lockedAccounts)} 个账号`, lockedAddresses > 0 && `${formatCount(lockedAddresses)} 个 IP`].filter(Boolean).join("、");
  const quiet = count === 0 && !locked;
  return (
    <Link href={count > 0 ? loginsHref({ result: "failed" }) : LOGINS_PATH} className={cn(s.logins, !quiet && s.failed)}>
      {quiet ? <Check aria-hidden /> : <ShieldAlert aria-hidden />}
      <span>
        {quiet ? `近 ${windowDays} 天没有登录失败，现在也没有锁着的` : `近 ${windowDays} 天有 ${formatCount(count)} 次登录失败${locked && `，现在锁着 ${locked}`}`}
        <small>用户名写错的不在内</small>
      </span>
    </Link>
  );
}

function MailLine({ windowDays, count, latest }: AdminMailFailures) {
  return (
    <Link href={opsHref({})} className={cn(s.logins, s.failed)}>
      <MailX aria-hidden />
      <span>
        近 {windowDays} 天有 {formatCount(count)} 封信没寄出
        <small>
          最近一封是「{latest.letter}」，{latest.reason}
        </small>
      </span>
    </Link>
  );
}

function Todo({ label, total, byType, href, none }: { label: string; total: number; byType: AdminTypeCount[]; href: string; none: string }) {
  const typeLabel = useMediaTypeLabel();
  const detail = byType.map((t) => `${adminTypeName(t.mediaType, typeLabel)} ${formatCount(t.count)}`).join(" · ");
  return (
    <li>
      <Link href={href}>
        <b>{formatCount(total)}</b>
        <span>
          {label}
          <small title={detail}>{detail || none}</small>
        </span>
        <ChevronRight aria-hidden />
      </Link>
    </li>
  );
}
