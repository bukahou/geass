"use client";

/**
 * 发信: 近几天寄出几封、没寄出几封, 没寄出的最近几条是什么、为什么。
 * ⭐ 「寄出」是发信服务器收下了, ⛔ 不说「送达」: 收没收到这里不知道。
 */
import { getAdminMail } from "@/api/v2/generated/admin/admin";
import type { AdminMailReport } from "@/api/v2/generated/model";
import { BlockSkeleton, SectionFailure } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useAdminVersion } from "../adminVersion";
import { formatCount } from "../format";
import { Panel } from "../Panel";
import tag from "../TypeTag.module.css";
import { useReport } from "../useReport";
import { When } from "../When";
import s from "./Ops.module.css";

export function MailPanel() {
  const { data, failed, reload } = useReport(() => getAdminMail(), useAdminVersion());
  return (
    <Panel title="发信" sub={data?.enabled ? `近 ${data.windowDays} 天` : undefined}>
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <BlockSkeleton height={96} />}
      {!failed && data && (data.enabled ? <Deliveries report={data} /> : <p className={s.note}>这个环境不发信。</p>)}
    </Panel>
  );
}

function Deliveries({ report: { generatedAt, sent, failed, lastSentAt, recentFailures } }: { report: AdminMailReport }) {
  return (
    <>
      <dl className={s.facts}>
        <div>
          <dt>寄出</dt>
          <dd>{formatCount(sent)} 封</dd>
        </div>
        <div>
          <dt>没寄出</dt>
          <dd>{failed > 0 ? <span className={cn(tag.tag, tag.bad)}>{formatCount(failed)} 封</span> : "0 封"}</dd>
        </div>
        <div>
          <dt>最近寄出</dt>
          <dd>{lastSentAt ? <When at={lastSentAt} now={generatedAt} /> : "还没有"}</dd>
        </div>
      </dl>
      {recentFailures.length > 0 && (
        <ul className={s.unsent} aria-label="没寄出的最近几封">
          {recentFailures.map(({ at, letter, reason }, i) => (
            <li key={i}>
              {letter}
              <small>
                {reason} · <When at={at} now={generatedAt} />
              </small>
            </li>
          ))}
        </ul>
      )}
      <p className={cn(s.note, s.after)}>寄出是发信服务器收下了，不等于对方收到。</p>
    </>
  );
}
