"use client";

/** 需要处理: 每项资料缺多少 (带按类型的数量), 下面是近期登录失败的次数。只显示数字, 还不能点进去。 */
import { Check, ShieldAlert } from "lucide-react";
import type { AdminFailedLogins, AdminMetadataField, AdminMetadataGap } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { adminTypeName, formatCount } from "../format";
import { Panel } from "../Panel";
import s from "./Overview.module.css";

const FIELD_NAME: Record<AdminMetadataField, string> = { tags: "标签", description: "简介", releaseDate: "发行日期", cover: "封面" };

export function TodoPanel({ gaps, failedLogins, className }: { gaps: AdminMetadataGap[]; failedLogins: AdminFailedLogins; className?: string }) {
  const typeLabel = useMediaTypeLabel();
  return (
    <Panel title="需要处理" sub="资料没填全的作品" className={className}>
      <ul className={s.todo}>
        {gaps.map((g) => {
          const detail = g.byType.map((t) => `${adminTypeName(t.mediaType, typeLabel)} ${formatCount(t.count)}`).join(" · ");
          return (
            <li key={g.field}>
              <b>{formatCount(g.total)}</b>
              <span>
                没有{FIELD_NAME[g.field]}
                <small title={detail}>{detail || "都填了"}</small>
              </span>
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
