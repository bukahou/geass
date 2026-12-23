"use client";

/**
 * 观看 —— 每天看了多久、几点在看、看完了多少、最近看了什么、每一类看过多少。
 * ⭐ 看近几天写在网址里 (?days=), 可选项由后端给 (dayOptions), 第一个是默认、不进网址。
 */
import { useSearchParams } from "next/navigation";
import { getAdminWatchReport } from "@/api/v2/generated/admin/admin";
import { SectionFailure, Seg } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useAdminVersion } from "../adminVersion";
import { durationText } from "../format";
import { ChartPanel } from "../chart/ChartPanel";
import { DOMAIN_SERIES, dayRows } from "../chart/watchDays";
import { LibraryTable } from "../LibraryTable";
import { PageHead, Panel } from "../Panel";
import { PageSkeleton } from "../PageSkeleton";
import { useReport } from "../useReport";
import { WatchFeed } from "../WatchFeed";
import grid from "../PageGrid.module.css";
import { CompletionPanel } from "./CompletionPanel";

const HOUR_SERIES = [{ name: "观看", color: "var(--tx3)" }];

export function WatchPage() {
  // 网址里的值原样交给后端判断合不合法; 不是数字的当没写
  const param = Number(useSearchParams().get("days"));
  const asked = Number.isInteger(param) && param !== 0 ? param : undefined;
  const { data, loading, failed, reload } = useReport(() => getAdminWatchReport({ days: asked }), `${asked ?? 0}#${useAdminVersion()}`);
  const options = data?.dayOptions ?? [];
  return (
    <>
      <PageHead
        title="观看"
        sub={data ? `近 ${data.days} 天共 ${durationText(data.totalSeconds)}` : undefined}
        right={
          options.length > 0 && (
            <Seg
              label="看近几天"
              value={String(asked ?? options[0])}
              items={options.map((n, i) => ({ key: String(n), label: `近 ${n} 天`, href: i === 0 ? "/admin/watch" : `/admin/watch?days=${n}` }))}
            />
          )
        }
      />
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <PageSkeleton />}
      {!failed && data && (
        <div className={cn(grid.grid, loading && grid.busy)} aria-busy={loading}>
          <ChartPanel className={grid.c12} title="每天看了多久" rows={dayRows(data.trend)} series={DOMAIN_SERIES} height={250} rowName="日期" />
          <Panel className={grid.c7} title="最近观看" sub="同一天看同一部合成一条">
            <WatchFeed works={data.recentWatches} now={data.generatedAt} />
          </Panel>
          <div className={cn(grid.c5, grid.stack)}>
            <ChartPanel
              title="几点在看"
              sub={`近 ${data.hours.windowDays} 天累计`}
              rows={data.hours.items.map((h) => ({ tick: String(h.hour), title: `${h.hour}:00 到 ${h.hour + 1}:00`, seconds: [h.seconds] }))}
              series={HOUR_SERIES}
              height={170}
              tickEvery={4}
              rowName="时段"
            />
            <CompletionPanel completion={data.completion} />
          </div>
          <Panel className={grid.c12} title="每一类看过多少" flush>
            <LibraryTable types={data.libraryTypes} now={data.generatedAt} />
          </Panel>
        </div>
      )}
    </>
  );
}
