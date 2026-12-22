"use client";
import { useCallback, useEffect, useState } from "react";
import { AdminShell } from "@/components/AdminShell";
import { Panel } from "@/components/Panel";
import { StatCard } from "@/components/StatCard";
import { Loading, ErrorBox } from "@/components/State";
import { fetchCacheStatus, purgeCache, type CacheStatus } from "@/api/admin";
import { toErrorMessage } from "@/api/client";
import { fmtNum, mediaTypeNames } from "@/lib/format";

/** 没有查询缓存的类型 (音乐、音声): 后端按类型清会拒绝, 所以不出按钮 */
const UNCACHED_TYPES = ["album", "voice"];

export default function OpsPage() {
  const [status, setStatus] = useState<CacheStatus | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState("");

  const reload = useCallback(() => {
    fetchCacheStatus().then(setStatus).catch((e) => setError(toErrorMessage(e)));
  }, []);
  useEffect(reload, [reload]);

  const doPurge = async (resource?: string) => {
    setBusy(resource ?? "__all__"); setNotice(""); setError("");
    try {
      const r = await purgeCache(resource);
      setNotice(`已清除 ${r.deletedKeys} 个缓存 key${resource ? `（${mediaTypeNames[resource] ?? resource}）` : "（全部）"}`);
      reload();
    } catch (e) {
      setError(toErrorMessage(e));
    } finally {
      setBusy("");
    }
  };

  const hitRate = status && status.keyspaceHits + status.keyspaceMisses > 0
    ? (status.keyspaceHits / (status.keyspaceHits + status.keyspaceMisses) * 100).toFixed(2)
    : null;

  return (
    <AdminShell>
      <h1 className="text-xl font-bold mb-5">运维</h1>
      {error && <div className="mb-4"><ErrorBox message={error} /></div>}
      {notice && (
        <div className="mb-4 rounded-lg border px-4 py-3 text-sm"
          style={{ borderColor: "var(--good)", color: "var(--good)" }}>{notice}</div>
      )}
      {!status && !error && <Loading />}
      {status && (
        <div className="space-y-5">
          <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
            <StatCard label="Redis" value={status.available ? "可用" : "不可用"} />
            <StatCard label="media 缓存 key 数" value={fmtNum(status.mediaKeyCount)} />
            <StatCard label="命中 / 未命中" value={`${fmtNum(status.keyspaceHits)} / ${fmtNum(status.keyspaceMisses)}`}
              sub="Redis 实例级统计" />
            <StatCard label="命中率" value={hitRate ? `${hitRate}%` : "—"} />
          </div>
          <Panel title="清除 media 查询缓存">
            <p className="text-xs mb-3" style={{ color: "var(--text-dim)" }}>
              入库脚本直写 TiDB, media 服务不知道有新内容 —— 入库后点这里, 新内容立即可见
              (否则等 12h TTL 兜底)。清除只影响缓存, 下次请求自动重建。
            </p>
            <div className="flex flex-wrap gap-2">
              <button onClick={() => doPurge()} disabled={!!busy || !status.available}
                className="px-3 py-1.5 rounded-lg text-xs font-medium disabled:opacity-50"
                style={{ background: "var(--accent)", color: "#fff" }}>
                {busy === "__all__" ? "清除中…" : "清除全部"}
              </button>
              {Object.entries(mediaTypeNames).filter(([k]) => !UNCACHED_TYPES.includes(k)).map(([k, name]) => (
                <button key={k} onClick={() => doPurge(k)} disabled={!!busy || !status.available}
                  className="px-3 py-1.5 rounded-lg text-xs border disabled:opacity-50"
                  style={{ borderColor: "var(--border)", color: "var(--text-dim)" }}>
                  {busy === k ? "…" : `仅 ${name}`}
                </button>
              ))}
            </div>
          </Panel>
        </div>
      )}
    </AdminShell>
  );
}
