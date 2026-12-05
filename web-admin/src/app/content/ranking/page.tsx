"use client";
import { useEffect, useState } from "react";
import { AdminShell } from "@/components/AdminShell";
import { Panel } from "@/components/Panel";
import { MediaTypeSelect } from "@/components/MediaTypeSelect";
import { Loading, ErrorBox } from "@/components/State";
import { fetchRanking, type RankedItem } from "@/api/admin";
import { toErrorMessage } from "@/api/client";
import { fmtNum } from "@/lib/format";

const ORDERS = [
  { key: "view", label: "观看人数榜" },
  { key: "favorite", label: "收藏榜" },
  { key: "conversion", label: "转化率榜" },
] as const;

export default function RankingPage() {
  const [mediaType, setMediaType] = useState("anime");
  const [order, setOrder] = useState<(typeof ORDERS)[number]["key"]>("view");
  const [items, setItems] = useState<RankedItem[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    setItems(null); setError("");
    fetchRanking(mediaType, order, 30)
      .then(setItems)
      .catch((e) => setError(toErrorMessage(e)));
  }, [mediaType, order]);

  return (
    <AdminShell>
      <h1 className="text-xl font-bold mb-5">内容排行</h1>
      <div className="space-y-4">
        <MediaTypeSelect value={mediaType} onChange={setMediaType} />
        <Panel title={`${ORDERS.find(o => o.key === order)?.label} · Top 30`}
          actions={
            <div className="flex gap-1.5">
              {ORDERS.map(o => (
                <button key={o.key} onClick={() => setOrder(o.key)}
                  className="px-2.5 py-1 rounded text-xs border"
                  style={order === o.key
                    ? { background: "var(--accent)", borderColor: "var(--accent)", color: "#fff" }
                    : { borderColor: "var(--border)", color: "var(--text-dim)" }}>
                  {o.label}
                </button>
              ))}
            </div>
          }>
          {error && <ErrorBox message={error} />}
          {!items && !error && <Loading />}
          {items && (
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-xs" style={{ color: "var(--text-dim)" }}>
                  <th className="pb-2 w-10">#</th><th className="pb-2">标题</th>
                  <th className="pb-2 text-right">观看人数</th><th className="pb-2 text-right">收藏</th>
                  <th className="pb-2 text-right">转化率</th>
                </tr>
              </thead>
              <tbody>
                {items.map((it, i) => (
                  <tr key={it.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                    <td className="py-1.5 tabular-nums" style={{ color: "var(--text-dim)" }}>{i + 1}</td>
                    <td className="py-1.5 truncate max-w-xs">{it.title || `#${it.id}`}</td>
                    <td className="py-1.5 text-right tabular-nums">{fmtNum(it.viewCount)}</td>
                    <td className="py-1.5 text-right tabular-nums">{fmtNum(it.favoriteCount)}</td>
                    <td className="py-1.5 text-right tabular-nums">
                      {it.viewCount > 0 ? `${(it.conversion * 100).toFixed(1)}%` : "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Panel>
      </div>
    </AdminShell>
  );
}
