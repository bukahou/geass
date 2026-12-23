"use client";

/** 作品列表: 点一行打开侧板, 点表头换排序 (都是从大到小 / 从新到旧)。窄屏变成一部一块, 只留要紧的几项。 */
import Link from "next/link";
import { ArrowDown } from "lucide-react";
import type { AdminWorkPage, AdminWorkSort } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { jstDay } from "@/components/me/format";
import { worksHref, type WorksQuery } from "../adminPath";
import { adminTypeName, durationText, formatCount, momentText } from "../format";
import { OpenWorkLink, useOpenHref, useRowLink } from "../OpenWorkLink";
import table from "../Table.module.css";
import { MissingTag, TypeTag } from "../TypeTag";
import { When } from "../When";
import { hiddenName, useHidden } from "../workName";
import { WorkThumb } from "../WorkThumb";
import s from "./Works.module.css";

const SORTS: { key: AdminWorkSort; label: string }[] = [
  { key: "viewers", label: "观看人数" },
  { key: "favorites", label: "收藏" },
  { key: "watchedSeconds", label: "观看时长" },
  { key: "lastWatchedAt", label: "最近观看" },
  { key: "addedAt", label: "入库" },
];

export function WorksTable({ page, query }: { page: AdminWorkPage; query: WorksQuery }) {
  const typeLabel = useMediaTypeLabel();
  const isHidden = useHidden();
  const open = useOpenHref();
  const rowLink = useRowLink();
  const none = <span className={table.dim}>—</span>;
  const count = (n: number) => (n > 0 ? formatCount(n) : <span className={table.dim}>0</span>);
  return (
    <div className={table.scroll}>
      <table className={cn(table.table, table.flush, table.stack, s.works)}>
        <thead>
          <tr>
            <th>作品</th>
            <th>类型</th>
            <th>资料</th>
            {SORTS.map(({ key, label }) => (
              <th key={key} className={table.num} aria-sort={page.sort === key ? "descending" : undefined}>
                <Link href={worksHref({ ...query, sort: key, page: undefined })} scroll={false} className={cn(s.sort, page.sort === key && s.sorted)}>
                  {label}
                  {page.sort === key && <ArrowDown aria-hidden />}
                </Link>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {page.items.map((w) => {
            const hidden = isHidden(w.private);
            return (
              <tr key={`${w.mediaType}:${w.mediaId}`} className={table.linked} onClick={rowLink(open(w.mediaType, w.mediaId), { scroll: false })}>
                <td>
                  <div className={s.work}>
                    <WorkThumb mediaType={w.mediaType} coverUrl={w.coverUrl} hidden={hidden} />
                    <div>
                      <OpenWorkLink mediaType={w.mediaType} mediaId={w.mediaId}>
                        <b>{hidden ? hiddenName(w.mediaId) : w.title}</b>
                      </OpenWorkLink>
                      <small>{hidden ? `${adminTypeName(w.mediaType, typeLabel)} · 私密空间` : w.subtitle}</small>
                    </div>
                  </div>
                </td>
                <td>
                  <TypeTag mediaType={w.mediaType} isPrivate={w.private} />
                </td>
                <td>
                  <MissingTag missing={w.missing} />
                </td>
                <td className={table.num} data-label="观看">
                  {w.viewers === undefined ? <span className={table.dim} title={`${adminTypeName(w.mediaType, typeLabel)}不记观看`}>—</span> : count(w.viewers)}
                </td>
                <td className={cn(table.num, table.wideOnly)}>{count(w.favorites)}</td>
                <td className={cn(table.num, table.wideOnly)}>{w.watchedSeconds > 0 ? durationText(w.watchedSeconds) : none}</td>
                <td className={cn(table.num, table.wideOnly)}>{w.lastWatchedAt ? <When at={w.lastWatchedAt} now={page.generatedAt} /> : none}</td>
                <td className={table.num} data-label="入库">
                  {w.addedAt ? (
                    <time dateTime={w.addedAt} title={momentText(w.addedAt)}>
                      {jstDay(w.addedAt)}
                    </time>
                  ) : (
                    none
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
