"use client";

/** 需要处理: 画质上没处理的、每项资料缺多少 (都带按类型的数量), 点进去就是那些作品; 下面是近期登录失败的次数。 */
import Link from "next/link";
import { Check, ChevronRight, ShieldAlert } from "lucide-react";
import type { AdminFailedLogins, AdminMetadataGap, AdminQualityTodo, AdminTypeCount } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { qualityHref, worksHref } from "../adminPath";
import { adminTypeName, formatCount } from "../format";
import { FIELD_NAME } from "../metadataFields";
import { Panel } from "../Panel";
import s from "./Overview.module.css";

interface Props {
  quality: AdminQualityTodo;
  gaps: AdminMetadataGap[];
  failedLogins: AdminFailedLogins;
  className?: string;
}

export function TodoPanel({ quality, gaps, failedLogins, className }: Props) {
  return (
    <Panel title="需要处理" sub="点进去就是那些作品" className={className}>
      <ul className={s.todo}>
        <Todo label="可能少了一截" {...quality.short} href={qualityHref({ state: "short" })} none="没有" />
        <Todo label="画质偏低" {...quality.low} href={qualityHref({})} none="都处理过了" />
        {gaps.map((g) => (
          <Todo key={g.field} label={`没有${FIELD_NAME[g.field]}`} total={g.total} byType={g.byType} href={worksHref({ scope: "all", missing: g.field })} none="都填了" />
        ))}
      </ul>
      <p className={cn(s.logins, failedLogins.count > 0 && s.failed)}>
        {failedLogins.count > 0 ? <ShieldAlert aria-hidden /> : <Check aria-hidden />}
        {failedLogins.count > 0 ? `近 ${failedLogins.windowDays} 天有 ${formatCount(failedLogins.count)} 次登录失败` : `近 ${failedLogins.windowDays} 天没有登录失败`}
      </p>
    </Panel>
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
