"use client";

/**
 * 操作记录 —— 谁、什么时候、做了什么; 批量的合成一条, 展开看每个对象改前改后。
 * ⭐ 一句话由后端给 (lead + 对象 + tail), 里面只有叫法没有内容; 私密作品隐藏着时, 名字换成编号, 改前改后只留「改了哪几项」。
 */
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { ChevronDown } from "lucide-react";
import { getAdminOperation, listAdminOperations } from "@/api/v2/generated/admin/admin";
import type { AdminOperation, AdminOperationKind, AdminOperationPage, ListAdminOperationsParams } from "@/api/v2/generated/model";
import { BlockSkeleton, SectionFailure, Seg } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { opsHref, opsQuery, type OpsQuery } from "../adminPath";
import { useAdminVersion } from "../adminVersion";
import { Avatar } from "../Avatar";
import { formatCount, momentText } from "../format";
import { ClearFilters, Empty, Pager, PastLastPage } from "../ListParts";
import { OpenUserLink } from "../OpenWorkLink";
import grid from "../PageGrid.module.css";
import { Panel } from "../Panel";
import { isRefusal, orRefusal } from "../refusal";
import { useReport } from "../useReport";
import { useHidden } from "../workName";
import { OperationSubjectName } from "./OperationSubjectName";
import s from "./Ops.module.css";

const KINDS: { key: AdminOperationKind; label: string }[] = [
  { key: "quality", label: "画质" },
  { key: "work", label: "资料" },
  { key: "account", label: "用户" },
  { key: "cache", label: "运维" },
];

export function OperationsPanel({ className }: { className: string }) {
  const query = opsQuery(new URLSearchParams(useSearchParams()));
  const { data, loading, failed, reload } = useReport(() => orRefusal(listAdminOperations(query as unknown as ListAdminOperationsParams)), `${JSON.stringify(query)}#${useAdminVersion()}`);
  const page = data && !isRefusal(data) ? data : null;
  return (
    <Panel flush title="操作记录" sub={page ? `${formatCount(page.total)} 次` : undefined} className={className}>
      <div className={s.filters}>
        <Seg
          label="哪一类操作"
          value={query.kind ?? "all"}
          items={[{ key: "all", label: "全部", href: opsHref({}) }, ...KINDS.map(({ key, label }) => ({ key, label, href: opsHref({ kind: key }) }))]}
        />
      </div>
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <BlockSkeleton height={320} />}
      {!failed && data && isRefusal(data) && (
        <Empty title="没法按这个条件找">
          {data.message}。<ClearFilters href={opsHref({})} />
        </Empty>
      )}
      {!failed && page && (
        <div className={cn(loading && grid.busy)} aria-busy={loading}>
          {page.items.length > 0 ? (
            <ul className={s.log}>
              {page.items.map((op) => (
                <OperationRow key={op.id} op={op} />
              ))}
            </ul>
          ) : (
            <NoOperations page={page} query={query} />
          )}
          {page.items.length > 0 && page.pageCount > 1 && <Pager page={page} hrefOf={(n) => opsHref({ ...query, page: n })} />}
        </div>
      )}
    </Panel>
  );
}

function NoOperations({ page, query }: { page: AdminOperationPage; query: OpsQuery }) {
  if (page.total > 0) return <PastLastPage page={page} hrefOf={(n) => opsHref({ ...query, page: n })} />;
  return <Empty title="还没有记录">标画质、改资料、授权、封禁、清缓存都会记在这里。</Empty>;
}

function OperationRow({ op }: { op: AdminOperation }) {
  const [open, setOpen] = useState(false);
  const more = op.subjectCount > op.subjects.length;
  const actor = op.actor.name;
  return (
    <li>
      <div className={s.op}>
        <Avatar name={actor ?? "?"} url={op.actor.avatarUrl} />
        <div>
          <p>
            {op.lead}{" "}
            {op.subjects.map((subject, i) => (
              <span key={i}>
                {i > 0 && "、"}
                <OperationSubjectName subject={subject} />
              </span>
            ))}
            {more && ` 等 ${formatCount(op.subjectCount)} ${op.subjects[0]?.kind === "work" ? "部" : "个"}`} {op.tail}
          </p>
          <small>
            <OpenUserLink userId={actor === undefined ? undefined : op.actor.userId}>{actor ?? "已注销的账号"}</OpenUserLink> · <time dateTime={op.at}>{momentText(op.at)}</time>
          </small>
        </div>
        <button type="button" className={s.toggle} aria-expanded={open} aria-label={open ? "收起改前改后" : "看改前改后"} onClick={() => setOpen(!open)}>
          <ChevronDown aria-hidden />
        </button>
      </div>
      {open && <OperationDetails id={op.id} />}
    </li>
  );
}

function OperationDetails({ id }: { id: string }) {
  const { data, failed, reload } = useReport(() => orRefusal(getAdminOperation(id)), id);
  const isHidden = useHidden();
  if (failed) return <SectionFailure onRetry={reload} />;
  if (!data) return <BlockSkeleton height={72} className={s.details} />;
  if (isRefusal(data)) return <p className={cn(s.details, s.note)}>{data.message}。</p>;
  return (
    // 批量的一次可能有几百个: 在自己的框里滚
    <div className={s.details} tabIndex={0} role="group" aria-label="改前改后">
      {data.items.map(({ subject, changes }, i) => (
        <div key={i} className={s.item}>
          <b>
            <OperationSubjectName subject={subject} />
          </b>
          {isHidden(subject.private) ? (
            <p className={s.note}>改了{changes.map((c) => c.label).join("、")}。私密作品隐藏着，不显示内容。</p>
          ) : (
            changes.map((c) => (
              <dl key={c.label} className={s.change}>
                <dt>{c.label}</dt>
                <dd>
                  <del>{c.before || "没填"}</del>
                  <span aria-label="改成">→</span>
                  {c.after || "没填"}
                </dd>
              </dl>
            ))
          )}
        </div>
      ))}
    </div>
  );
}
