"use client";

/**
 * 主站的缓存: 每一份几条、最近入库、清除; 全部清除要点第二下。
 * ⭐ 缓存服务连不上时, 条数是「不知道」, ⛔ 不显示成 0。
 */
import { useState } from "react";
import { purgeAdminCache, purgeAdminCacheGroup } from "@/api/v2/generated/admin/admin";
import type { AdminCacheKey, AdminCachePurged, AdminCacheReport } from "@/api/v2/generated/model";
import { Button, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { toast } from "@/store/toastStore";
import { ConfirmButton } from "../ConfirmButton";
import { adminTypeName, formatCount } from "../format";
import { Panel } from "../Panel";
import table from "../Table.module.css";
import tag from "../TypeTag.module.css";
import { When } from "../When";
import { isFailure, useWriting, writeOnce } from "../writeOnce";
import { CACHE_STATE_NAME, cacheName } from "./cacheText";
import s from "./Ops.module.css";

export function CachePanel({ report: { generatedAt, state, groups, uncachedTypes, ttlHours }, className }: { report: AdminCacheReport; className: string }) {
  const typeLabel = useMediaTypeLabel();
  const busy = useWriting((st) => st.what) !== null;
  const [failure, setFailure] = useState<string | null>(null);
  const usable = state === "ok";
  const unknown = <span className={table.dim}>不知道</span>;

  const purge = async (key: AdminCacheKey | undefined, request: () => Promise<AdminCachePurged>) => {
    const result = await writeOnce(`cache:${key ?? "all"}`, request);
    if (result === null) return;
    setFailure(null);
    if (isFailure(result)) return setFailure(`没有清掉：${result.failure}`);
    const { deleted, recorded } = result.done;
    toast(`已清除${cacheName(key, typeLabel)}的 ${formatCount(deleted)} 条缓存`);
    if (!recorded) setFailure("缓存已经清了，但这一次没有记进操作记录。");
  };

  return (
    <Panel
      flush
      title="网站缓存"
      className={className}
      right={
        <ConfirmButton confirm="确定全部清除" disabled={busy || !usable} onConfirm={() => purge(undefined, purgeAdminCache)}>
          全部清除
        </ConfirmButton>
      }
    >
      <p className={cn(s.note, s.intro)}>
        新作品入库后，列表和搜索里马上就有；筛选的选项（季度、题材、片商这些）是缓存着的，要清除一次，或者最多等 {ttlHours} 小时自己更新。清除不会丢数据，只是下一次打开会慢一点。
      </p>
      {!usable && (
        <p className={s.failure} role="status">
          {state === "unreachable" ? "现在连不上缓存服务，不知道有几条，也清不了。主站照常能用，只是慢一点。" : "这个环境没有启用缓存，不用清。"}
        </p>
      )}
      {failure && (
        <p className={s.failure} role="alert">
          {failure}
        </p>
      )}
      <div className={table.scroll}>
        <table className={cn(table.table, table.flush, table.stack, s.cache)}>
          <thead>
            <tr>
              <th>类型</th>
              <th className={table.num}>缓存条数</th>
              <th className={table.num}>最近入库</th>
              <th aria-label="操作" />
            </tr>
          </thead>
          <tbody>
            {groups.map(({ key, entries, latestAddedAt }) => (
              <tr key={key}>
                <td>
                  <b>{cacheName(key, typeLabel)}</b>
                  {key === "tag" && <span className={table.dim}>，各类共用</span>}
                </td>
                <td className={table.num} data-label="缓存">
                  {entries === undefined ? unknown : formatCount(entries)}
                </td>
                <td className={table.num} data-label="最近入库">
                  {latestAddedAt ? <When at={latestAddedAt} now={generatedAt} /> : <span className={table.dim}>—</span>}
                </td>
                <td>
                  <Button size="sm" disabled={busy || !usable} label={`清除${cacheName(key, typeLabel)}的缓存`} onClick={() => purge(key, () => purgeAdminCacheGroup(key))}>
                    清除
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {uncachedTypes.length > 0 && <p className={cn(s.note, s.flushNote)}>{uncachedTypes.map((t) => adminTypeName(t, typeLabel)).join("、")}没有缓存，入库后直接看得到。</p>}
    </Panel>
  );
}

export function CacheServicePanel({ report: { state, totalEntries, hitPercent }, className }: { report: AdminCacheReport; className: string }) {
  return (
    <Panel title="缓存服务" className={className}>
      <dl className={s.facts}>
        <div>
          <dt>状态</dt>
          <dd>
            <span className={cn(tag.tag, state === "ok" && tag.ok, state === "unreachable" && tag.bad)}>{CACHE_STATE_NAME[state]}</span>
          </dd>
        </div>
        <div>
          <dt>缓存条数</dt>
          <dd>{totalEntries === undefined ? "不知道" : formatCount(totalEntries)}</dd>
        </div>
        <div>
          <dt>命中率</dt>
          <dd>{hitPercent === undefined ? "不知道" : `${hitPercent}%`}</dd>
        </div>
      </dl>
      <p className={cn(s.note, s.after)}>命中率算的是整个缓存服务，登录和权限也在用它，所以偏低不代表作品缓存没起作用。</p>
    </Panel>
  );
}
