"use client";
import { useEffect, useState } from "react";
import { AdminShell } from "@/components/AdminShell";
import { StatCard } from "@/components/StatCard";
import { Panel } from "@/components/Panel";
import { Chart } from "@/components/Chart";
import { Loading, ErrorBox } from "@/components/State";
import { fetchDashboard, fetchWatchTrend, type Dashboard, type TrendPoint } from "@/api/admin";
import { toErrorMessage } from "@/api/client";
import { fmtNum, fmtTime, mediaTypeName } from "@/lib/format";

export default function DashboardPage() {
  const [data, setData] = useState<Dashboard | null>(null);
  const [trend, setTrend] = useState<TrendPoint[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    Promise.all([fetchDashboard(), fetchWatchTrend(30)])
      .then(([d, t]) => { setData(d); setTrend(t); })
      .catch((e) => setError(toErrorMessage(e)));
  }, []);

  return (
    <AdminShell>
      <h1 className="text-xl font-bold mb-5">总览</h1>
      {error && <ErrorBox message={error} />}
      {!data && !error && <Loading />}
      {data && (
        <div className="space-y-5">
          <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
            <StatCard label="内容总量"
              value={fmtNum(data.mediaStats.reduce((s, m) => s + m.totalItems, 0))}
              sub={`${data.mediaStats.length} 个类型`} />
            <StatCard label="观看人次" value={fmtNum(data.mediaStats.reduce((s, m) => s + m.viewCountSum, 0))} />
            <StatCard label="总收藏" value={fmtNum(data.favoriteTotal)} />
            <StatCard label="用户数" value={fmtNum(data.userTotal)} sub={`观看事件 ${fmtNum(data.historyTotal)}`} />
          </div>

          <Panel title="近 30 天观看趋势">
            <Chart option={{
              xAxis: { type: "category", data: trend.map(p => p.date.slice(5)) },
              yAxis: [{ type: "value" }],
              legend: { textStyle: { color: "#8a93a8" }, top: 0 },
              series: [
                { name: "观看", type: "line", smooth: true, data: trend.map(p => p.playCount),
                  areaStyle: { opacity: 0.15 }, itemStyle: { color: "#8b7cf6" } },
                { name: "活跃用户", type: "line", smooth: true, data: trend.map(p => p.activeUsers),
                  itemStyle: { color: "#34d399" } },
              ],
            }} />
          </Panel>

          <div className="grid md:grid-cols-2 gap-5">
            <Panel title="各类型库存与消费">
              <table className="w-full text-sm">
                <thead>
                  <tr className="text-left text-xs" style={{ color: "var(--text-dim)" }}>
                    <th className="pb-2">类型</th><th className="pb-2 text-right">条数</th>
                    <th className="pb-2 text-right">观看人次</th><th className="pb-2 text-right">收藏</th>
                  </tr>
                </thead>
                <tbody>
                  {data.mediaStats.map(m => (
                    <tr key={m.mediaType} className="border-t" style={{ borderColor: "var(--border)" }}>
                      <td className="py-1.5">{mediaTypeName(m.mediaType)}</td>
                      <td className="py-1.5 text-right tabular-nums">{fmtNum(m.totalItems)}</td>
                      <td className="py-1.5 text-right tabular-nums">{fmtNum(m.viewCountSum)}</td>
                      <td className="py-1.5 text-right tabular-nums">{fmtNum(m.favoriteCountSum)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </Panel>
            <Panel title="最近入库">
              <ul className="space-y-2 text-sm">
                {data.recentItems.map(r => (
                  <li key={`${r.mediaType}-${r.id}`} className="flex items-center gap-2">
                    <span className="shrink-0 text-xs px-1.5 py-0.5 rounded"
                      style={{ background: "var(--panel-2)", color: "var(--accent)" }}>
                      {mediaTypeName(r.mediaType)}
                    </span>
                    <span className="truncate flex-1">{r.title || `#${r.id}`}</span>
                    <span className="shrink-0 text-xs tabular-nums" style={{ color: "var(--text-dim)" }}>
                      {fmtTime(r.createdAt)}
                    </span>
                  </li>
                ))}
              </ul>
            </Panel>
          </div>
        </div>
      )}
    </AdminShell>
  );
}
