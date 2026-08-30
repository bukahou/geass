"use client";
import { useEffect, useState } from "react";
import { AdminShell } from "@/components/AdminShell";
import { Panel } from "@/components/Panel";
import { Chart } from "@/components/Chart";
import { Loading, ErrorBox } from "@/components/State";
import { fetchWatchDepth, type WatchDepth } from "@/api/admin";
import { toErrorMessage } from "@/api/client";
import { mediaTypeName } from "@/lib/format";

export default function WatchPage() {
  const [data, setData] = useState<WatchDepth | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    fetchWatchDepth().then(setData).catch((e) => setError(toErrorMessage(e)));
  }, []);

  const cov = data?.coverage ?? [];
  const comp = data?.completion;
  return (
    <AdminShell>
      <h1 className="text-xl font-bold mb-5">观看分析</h1>
      {error && <ErrorBox message={error} />}
      {!data && !error && <Loading />}
      {data && (
        <div className="space-y-5">
          <Panel title="消费覆盖率 —— 库存里有多少真的被看过">
            <Chart height={300} option={{
              legend: { textStyle: { color: "#8a93a8" }, top: 0 },
              xAxis: { type: "category", data: cov.map(c => mediaTypeName(c.mediaType)) },
              yAxis: { type: "value" },
              series: [
                { name: "库存", type: "bar", data: cov.map(c => c.totalItems), itemStyle: { color: "#3b4358" } },
                { name: "被看过", type: "bar", data: cov.map(c => c.watchedItems), itemStyle: { color: "#8b7cf6" } },
              ],
            }} />
          </Panel>
          <div className="grid md:grid-cols-2 gap-5">
            <Panel title="完播分布 (全部历史记录)">
              {comp && (
                <Chart height={260} option={{
                  tooltip: { trigger: "item" },
                  legend: { textStyle: { color: "#8a93a8" }, bottom: 0 },
                  series: [{
                    type: "pie", radius: ["45%", "70%"],
                    label: { color: "#e6e9f0" },
                    data: [
                      { name: "已完播 (≥90%)", value: comp.completed, itemStyle: { color: "#34d399" } },
                      { name: "过半 (50–90%)", value: comp.aboveHalf, itemStyle: { color: "#fbbf24" } },
                      { name: "未过半 (<50%)", value: comp.belowHalf, itemStyle: { color: "#3b4358" } },
                    ],
                  }],
                }} />
              )}
            </Panel>
            <Panel title="动漫分集流失 —— 第几集弃番">
              <Chart height={260} option={{
                xAxis: { type: "category", name: "集数",
                  data: data.episodeDrop.map(e => `${e.episode}`) },
                yAxis: { type: "value" },
                series: [{ name: "观看数", type: "bar",
                  data: data.episodeDrop.map(e => e.playCount),
                  itemStyle: { color: "#8b7cf6" } }],
              }} />
            </Panel>
          </div>
        </div>
      )}
    </AdminShell>
  );
}
