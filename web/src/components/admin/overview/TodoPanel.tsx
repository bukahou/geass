"use client";

/** 需要处理: 每项资料缺多少 (带按类型的数量), 点进去是作品页里那些作品; 下面是近期登录失败的次数。 */
import Link from "next/link";
import { Check, ChevronRight, ShieldAlert } from "lucide-react";
import type { AdminFailedLogins, AdminMetadataGap } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { worksHref } from "../adminPath";
import { adminTypeName, formatCount } from "../format";
import { FIELD_NAME } from "../metadataFields";
import { Panel } from "../Panel";
import s from "./Overview.module.css";

export function TodoPanel({ gaps, failedLogins, className }: { gaps: AdminMetadataGap[]; failedLogins: AdminFailedLogins; className?: string }) {
  const typeLabel = useMediaTypeLabel();
  return (
    <Panel title="需要处理" sub="点进去就是那些作品" className={className}>
      <ul className={s.todo}>
        {gaps.map((g) => {
          const detail = g.byType.map((t) => `${adminTypeName(t.mediaType, typeLabel)} ${formatCount(t.count)}`).join(" · ");
          return (
            <li key={g.field}>
              <Link href={worksHref({ scope: "all", missing: g.field })}>
                <b>{formatCount(g.total)}</b>
                <span>
                  没有{FIELD_NAME[g.field]}
                  <small title={detail}>{detail || "都填了"}</small>
                </span>
                <ChevronRight aria-hidden />
              </Link>
            </li>
          );
        })}
      </ul>
      <p className={cn(s.logins, failedLogins.count > 0 && s.failed)}>
        {failedLogins.count > 0 ? <ShieldAlert aria-hidden /> : <Check aria-hidden />}
        {failedLogins.count > 0 ? `近 ${failedLogins.windowDays} 天有 ${formatCount(failedLogins.count)} 次登录失败` : `近 ${failedLogins.windowDays} 天没有登录失败`}
      </p>
    </Panel>
  );
}
