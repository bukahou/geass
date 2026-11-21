"use client";
/**
 * 管理台骨架: 左侧导航 + 顶栏 + 内容区 —— 布局模式借自 atlhyper_web 的 Sidebar。
 * 同时承担【软门禁】: 无 token 或没有 user:manage → 打回 /login (真门禁在 gateway, 见 lib/auth.ts)。
 */
import { useEffect, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import {
  LayoutDashboard, Trophy, Tags, Activity, Users, Wrench, LogOut,
} from "lucide-react";
import { clearSession, getUser, isAdminSession } from "@/lib/auth";
import { GeassMark } from "./GeassMark";

const NAV = [
  { href: "/", label: "总览", icon: LayoutDashboard },
  { href: "/content/ranking", label: "内容排行", icon: Trophy },
  { href: "/content/tags", label: "标签热度", icon: Tags },
  { href: "/content/watch", label: "观看分析", icon: Activity },
  { href: "/users", label: "用户", icon: Users },
  { href: "/ops", label: "运维", icon: Wrench },
];

export function AdminShell({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const [ready, setReady] = useState(false);

  useEffect(() => {
    if (!isAdminSession()) {
      router.replace("/login");
      return;
    }
    setReady(true);
  }, [router]);

  if (!ready) return null; // 门禁判定前不渲染, 避免闪一下内容

  const username = getUser()?.username ?? "";
  return (
    <div className="flex min-h-screen">
      <aside className="w-52 shrink-0 border-r flex flex-col"
        style={{ background: "var(--panel)", borderColor: "var(--border)" }}>
        <div className="px-5 py-5 flex items-center gap-2.5 text-lg font-bold tracking-wide"
          style={{ color: "var(--accent)" }}>
          <GeassMark size={20} />
          Geass 后台
        </div>
        <nav className="flex-1 px-2 space-y-1">
          {NAV.map(({ href, label, icon: Icon }) => {
            const active = pathname === href || (href !== "/" && pathname.startsWith(href));
            return (
              <button key={href} onClick={() => router.push(href)}
                className="w-full flex items-center gap-3 px-3 py-2 rounded-lg text-sm transition-colors"
                style={active
                  ? { background: "var(--panel-2)", color: "var(--accent)" }
                  : { color: "var(--text-dim)" }}>
                <Icon size={16} />
                {label}
              </button>
            );
          })}
        </nav>
        <div className="p-3 border-t flex items-center justify-between"
          style={{ borderColor: "var(--border)" }}>
          <span className="text-xs" style={{ color: "var(--text-dim)" }}>{username}</span>
          <button title="退出登录"
            onClick={() => { clearSession(); router.replace("/login"); }}
            style={{ color: "var(--text-dim)" }}>
            <LogOut size={15} />
          </button>
        </div>
      </aside>
      <main className="flex-1 min-w-0 p-6">{children}</main>
    </div>
  );
}
