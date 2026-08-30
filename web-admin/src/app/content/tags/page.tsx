"use client";
import { useEffect, useState } from "react";
import { AdminShell } from "@/components/AdminShell";
import { Panel } from "@/components/Panel";
import { Chart } from "@/components/Chart";
import { MediaTypeSelect } from "@/components/MediaTypeSelect";
import { Loading, ErrorBox } from "@/components/State";
import { fetchTagHeat, type TagHeatItem } from "@/api/admin";
import { toErrorMessage } from "@/api/client";
import { fmtNum } from "@/lib/format";

// album 无标签体系 (后端会拒), 不给选项
const TAGGED_TYPES = ["anime", "drama", "av", "ura_anime", "movie", "threed", "clip"];

export default function TagsPage() {
  const [mediaType, setMediaType] = useState("anime");
  const [tags, setTags] = useState<TagHeatItem[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    setTags(null); setError("");
    fetchTagHeat(mediaType).then(setTags).catch((e) => setError(toErrorMessage(e)));
  }, [mediaType]);

  const top = (tags ?? []).slice(0, 15);
  return (
    <AdminShell>
      <h1 className="text-xl font-bold mb-5">标签热度 —— 库存 vs 消费</h1>
      <div className="space-y-4">
        <MediaTypeSelect value={mediaType} onChange={setMediaType} types={TAGGED_TYPES} />
        {error && <ErrorBox message={error} />}
        {!tags && !error && <Loading />}
        {tags && (
          <>
            <Panel title="Top 15 (按观看次数)">
              <Chart height={360} option={{
                grid: { left: 90, right: 24, top: 24, bottom: 24 },
                legend: { textStyle: { color: "#8a93a8" }, top: 0 },
                xAxis: { type: "value" },
                yAxis: { type: "category", data: top.map(t => t.tagName).reverse() },
                series: [
                  { name: "作品数(库存)", type: "bar", data: top.map(t => t.itemCount).reverse(),
                    itemStyle: { color: "#3b4358" } },
                  { name: "观看次数(消费)", type: "bar", data: top.map(t => t.playCount).reverse(),
                    itemStyle: { color: "#8b7cf6" } },
                ],
              }} />
            </Panel>
            <Panel title={`全部标签 (${tags.length})`}>
              <div className="max-h-96 overflow-y-auto">
                <table className="w-full text-sm">
                  <thead className="sticky top-0" style={{ background: "var(--panel)" }}>
                    <tr className="text-left text-xs" style={{ color: "var(--text-dim)" }}>
                      <th className="pb-2">标签</th><th className="pb-2 text-right">作品数</th>
                      <th className="pb-2 text-right">被看过</th><th className="pb-2 text-right">观看次数</th>
                      <th className="pb-2 text-right">覆盖率</th>
                    </tr>
                  </thead>
                  <tbody>
                    {tags.map(t => (
                      <tr key={t.tagId} className="border-t" style={{ borderColor: "var(--border)" }}>
                        <td className="py-1.5">{t.tagName}</td>
                        <td className="py-1.5 text-right tabular-nums">{fmtNum(t.itemCount)}</td>
                        <td className="py-1.5 text-right tabular-nums">{fmtNum(t.watchedItemCount)}</td>
                        <td className="py-1.5 text-right tabular-nums">{fmtNum(t.playCount)}</td>
                        <td className="py-1.5 text-right tabular-nums"
                          style={{ color: t.watchedItemCount === 0 ? "var(--bad)" : "var(--text)" }}>
                          {t.itemCount > 0 ? `${Math.round(t.watchedItemCount / t.itemCount * 100)}%` : "—"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Panel>
          </>
        )}
      </div>
    </AdminShell>
  );
}
