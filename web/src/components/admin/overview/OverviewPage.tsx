"use client";

/**
 * 总览 —— 打开后台先看这一页: 看了多久、哪些资料要补、最近看了什么、最近入库了什么、每一类的情况。
 * 数字与口径全部来自 /api/v2/admin/overview, 这里只排版。
 */
import Link from "next/link";
import { getAdminOverview } from "@/api/v2/generated/admin/admin";
import { SectionFailure } from "@/components/desk";
import { durationParts, durationText, formatCount, momentText } from "../format";
import { ChartPanel } from "../chart/ChartPanel";
import { DOMAIN_SERIES, dayRows } from "../chart/watchDays";
import { useElementWidth } from "../chart/useElementWidth";
import { LibraryTable } from "../LibraryTable";
import { PageHead, Panel } from "../Panel";
import { PageSkeleton } from "../PageSkeleton";
import { useAdminVersion } from "../adminVersion";
import { useReport } from "../useReport";
import { WatchFeed } from "../WatchFeed";
import grid from "../PageGrid.module.css";
import { RecentAdditions } from "./RecentAdditions";
import { TodoPanel } from "./TodoPanel";
import s from "./Overview.module.css";

export function OverviewPage() {
  const { data, failed, reload } = useReport(() => getAdminOverview(), useAdminVersion());
  const [ref, width] = useElementWidth<HTMLDivElement>();
  const [day, time] = data ? momentText(data.generatedAt).split(" ") : [];
  return (
    <div ref={ref}>
      <PageHead title="总览" sub={data ? `${day}，更新于 ${time}` : undefined} />
      {failed && !data && <SectionFailure onRetry={reload} />}
      {!failed && !data && <PageSkeleton />}
      {data && (
        <div className={grid.grid}>
          <ChartPanel
            className={grid.c8}
            title="观看时长"
            sub={`近 ${data.watch.days.length} 天`}
            rows={dayRows(data.watch.days)}
            series={DOMAIN_SERIES}
            height={width > 900 ? 308 : 220}
            rowName="日期"
          >
            <div className={s.figures}>
              <Figure label="今天" seconds={data.watch.todaySeconds} hero />
              <Figure label="近 7 天" seconds={data.watch.last7DaysSeconds} note={`上一个 7 天是 ${durationText(data.watch.previous7DaysSeconds)}`} />
              <Figure label={`近 ${data.watch.days.length} 天`} seconds={data.watch.last30DaysSeconds} note={`${data.watch.watchedDays} 天有人看`} />
              <div className={s.figure}>
                <small>片库</small>
                <b>{formatCount(data.library.total)}</b>
                <em>本月新增 {formatCount(data.library.addedThisMonth)}</em>
              </div>
            </div>
          </ChartPanel>
          <TodoPanel className={grid.c4} quality={data.quality} gaps={data.gaps} failedLogins={data.failedLogins} mailFailures={data.mailFailures} />
          <Panel
            className={grid.c5}
            title="最近观看"
            right={
              <Link href="/admin/watch" className={grid.more}>
                全部观看
              </Link>
            }
          >
            <WatchFeed works={data.recentWatches} now={data.generatedAt} />
          </Panel>
          <RecentAdditions className={grid.c7} works={data.recentAdditions} />
          <Panel className={grid.c12} title="片库" sub="每一类有多少，看过多少" flush>
            <LibraryTable types={data.libraryTypes} now={data.generatedAt} />
          </Panel>
        </div>
      )}
    </div>
  );
}

function Figure({ label, seconds, note, hero }: { label: string; seconds: number; note?: string; hero?: boolean }) {
  return (
    <div className={hero ? `${s.figure} ${s.hero}` : s.figure}>
      <small>{label}</small>
      <b>
        {durationParts(seconds).map((p) => (
          <span key={p.unit}>
            {formatCount(p.value)}
            <u>{p.unit}</u>
          </span>
        ))}
      </b>
      {note && <em>{note}</em>}
    </div>
  );
}
