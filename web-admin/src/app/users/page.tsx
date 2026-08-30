"use client";
import { useEffect, useState } from "react";
import { AdminShell } from "@/components/AdminShell";
import { Panel } from "@/components/Panel";
import { Loading, ErrorBox } from "@/components/State";
import { fetchUserActivity, type UserActivity } from "@/api/admin";
import { toErrorMessage } from "@/api/client";
import { fmtNum, fmtTime } from "@/lib/format";

const ROLE_NAMES: Record<number, string> = { 1: "普通", 2: "VIP", 3: "管理员" };

export default function UsersPage() {
  const [users, setUsers] = useState<UserActivity[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    fetchUserActivity().then(setUsers).catch((e) => setError(toErrorMessage(e)));
  }, []);

  return (
    <AdminShell>
      <h1 className="text-xl font-bold mb-5">用户活跃</h1>
      <Panel title={`全部用户 (${users?.length ?? "…"})`}>
        {error && <ErrorBox message={error} />}
        {!users && !error && <Loading />}
        {users && (
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs" style={{ color: "var(--text-dim)" }}>
                <th className="pb-2">用户</th><th className="pb-2">角色</th><th className="pb-2">状态</th>
                <th className="pb-2 text-right">登录次数</th>
                <th className="pb-2 text-right">观看</th><th className="pb-2 text-right">收藏</th>
                <th className="pb-2 text-right">最后登录</th><th className="pb-2 text-right">最后观看</th>
              </tr>
            </thead>
            <tbody>
              {users.map(u => (
                <tr key={u.userId} className="border-t" style={{ borderColor: "var(--border)" }}>
                  <td className="py-2">{u.username}</td>
                  <td className="py-2">
                    <span className="text-xs px-1.5 py-0.5 rounded"
                      style={{ background: "var(--panel-2)",
                        color: u.role >= 3 ? "var(--accent)" : "var(--text-dim)" }}>
                      {ROLE_NAMES[u.role] ?? u.role}
                    </span>
                  </td>
                  <td className="py-2 text-xs"
                    style={{ color: u.status === "active" ? "var(--good)" : "var(--bad)" }}>
                    {u.status}
                  </td>
                  <td className="py-2 text-right tabular-nums">{fmtNum(u.loginCount)}</td>
                  <td className="py-2 text-right tabular-nums">{fmtNum(u.historyCount)}</td>
                  <td className="py-2 text-right tabular-nums">{fmtNum(u.favoriteCount)}</td>
                  <td className="py-2 text-right tabular-nums text-xs" style={{ color: "var(--text-dim)" }}>
                    {fmtTime(u.lastLoginAt)}
                  </td>
                  <td className="py-2 text-right tabular-nums text-xs" style={{ color: "var(--text-dim)" }}>
                    {fmtTime(u.lastPlayedAt)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <p className="mt-3 text-xs" style={{ color: "var(--text-dim)" }}>
          ⚠️ 「登录次数 / 最后登录」目前只覆盖密码登录 —— akasha 联邦与免密 token 路径尚未记录 (登录追踪任务)。
        </p>
      </Panel>
    </AdminShell>
  );
}
