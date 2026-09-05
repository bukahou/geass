"use client";
import { useEffect, useState } from "react";
import { AdminShell } from "@/components/AdminShell";
import { Panel } from "@/components/Panel";
import { Loading, ErrorBox } from "@/components/State";
import { fetchUserActivity, type UserActivity } from "@/api/admin";
import { toErrorMessage } from "@/api/client";
import { fmtNum, fmtTime } from "@/lib/format";

/**
 * 权限的中文显示名。
 *
 * ⚠️ 权限【不是档位】—— 它们互相独立, 一个用户可以同时有多条, 也可以一条都没有。
 * ⭐ 一条都没有是【正常状态】而不是"最低档": 收藏/历史只要求有账号, 不要求权限。
 * ⛔ 所以这里没有"普通用户"这个条目 —— 那是旧 role 模型的概念。
 */
const PERM_NAMES: Record<string, string> = {
  "*": "超级管理员",
  "user:manage": "人员管理",
  "content:manage": "内容管理",
  "content:adult": "成人内容",
};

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
                        color: u.permissions?.length ? "var(--accent)" : "var(--text-dim)" }}>
                      {u.permissions?.length
                        ? u.permissions.map((p) => PERM_NAMES[p] ?? p).join(" · ")
                        : "—"}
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
