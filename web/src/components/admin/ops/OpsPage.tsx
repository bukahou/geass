"use client";

/** 运维 —— 主站的缓存 (每一份几条、清掉)、发信 (寄没寄出去) 与后台的操作记录 (谁做过什么)。三块各取各的, 一块取不到不影响别的。 */
import { getAdminCache } from "@/api/v2/generated/admin/admin";
import { BlockSkeleton, SectionFailure } from "@/components/desk";
import { useAdminVersion } from "../adminVersion";
import grid from "../PageGrid.module.css";
import { PageHead, Panel } from "../Panel";
import { useReport } from "../useReport";
import { CachePanel, CacheServicePanel } from "./CachePanel";
import { MailPanel } from "./MailPanel";
import { OperationsPanel } from "./OperationsPanel";
import s from "./Ops.module.css";

export function OpsPage() {
  const { data, failed, reload } = useReport(() => getAdminCache(), useAdminVersion());
  return (
    <>
      <PageHead title="运维" />
      <div className={grid.grid}>
        {failed && (
          <Panel className={grid.c8} title="网站缓存">
            <SectionFailure onRetry={reload} />
          </Panel>
        )}
        {!failed && !data && <BlockSkeleton height={420} className={`${grid.c8} ${s.skeleton}`} />}
        {!failed && data && <CachePanel report={data} className={grid.c8} />}
        <div className={`${grid.c4} ${grid.stack}`}>
          {!failed && data && <CacheServicePanel report={data} />}
          <MailPanel />
        </div>
        <OperationsPanel className={grid.c12} />
      </div>
    </>
  );
}
