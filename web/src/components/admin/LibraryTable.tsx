"use client";

/** 片库: 每一类有多少、看过多少, 点一行去作品页只看这一类。窄屏变成一类一块。 */
import Link from "next/link";
import type { AdminLibraryTypes } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { worksHref } from "./adminPath";
import { adminTypeName, durationText, formatCount, percentText } from "./format";
import { useRowLink } from "./OpenWorkLink";
import { When } from "./When";
import table from "./Table.module.css";
import s from "./LibraryTable.module.css";

export function LibraryTable({ types, now }: { types: AdminLibraryTypes; now: string }) {
  const typeLabel = useMediaTypeLabel();
  const rowLink = useRowLink();
  const none = <span className={table.dim}>—</span>;
  return (
    <div className={table.scroll}>
      <table className={cn(table.table, table.flush, table.stack)}>
        <thead>
          <tr>
            <th>类型</th>
            <th className={table.num}>数量</th>
            <th className={s.share}>看过的比例</th>
            <th className={table.num}>看过</th>
            <th className={table.num}>收藏</th>
            <th className={table.num}>近 {types.windowDays} 天观看</th>
            <th className={table.num}>最近入库</th>
          </tr>
        </thead>
        <tbody>
          {types.items.map((t) => (
            <tr key={t.mediaType} className={table.linked} onClick={rowLink(worksHref({ type: t.mediaType }))}>
              <td>
                <Link href={worksHref({ type: t.mediaType })}>
                  <b>{adminTypeName(t.mediaType, typeLabel)}</b>
                </Link>
              </td>
              <td className={table.num} data-label="数量">
                {formatCount(t.total)}
              </td>
              <td className={t.watched ? undefined : table.wideOnly}>
                {t.watched ? (
                  <div className={s.ratio}>
                    <span>
                      {/* 有人看过就至少露出一点, 免得和 0 分不清 */}
                      <i style={{ width: `${t.watched.count > 0 ? Math.max(t.watched.ratio * 100, 1) : 0}%`, background: t.private ? "var(--c-priv)" : "var(--c-pub)" }} />
                    </span>
                    <small>{percentText(t.watched.ratio)}</small>
                  </div>
                ) : (
                  <span className={table.dim}>音乐不记观看</span>
                )}
              </td>
              <td className={table.num} data-label="看过">
                {t.watched ? formatCount(t.watched.count) : none}
              </td>
              <td className={table.num} data-label="收藏">
                {formatCount(t.favorites)}
              </td>
              <td className={cn(table.num, table.wideOnly)}>{t.watchedSeconds > 0 ? durationText(t.watchedSeconds) : none}</td>
              <td className={cn(table.num, table.wideOnly)}>
                {t.latestAddedAt ? (
                  <When at={t.latestAddedAt} now={now} />
                ) : (
                  none
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
