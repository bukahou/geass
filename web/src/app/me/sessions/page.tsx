"use client";

/**
 * 登录设备 (/me/sessions) —— B7-03。
 *
 *   登录设备  5 台设备登着                     [登出其它设备]
 *   ┌───────────────────────────────────────────────┐
 *   │ 🖥 Chrome · macOS  [这台]                       │
 *   │    203.0.x.x · 最近活跃 3 分钟前 · 登录 10/8 · 到期 11/7 │
 *   │ 📱 Geass iOS                           [登出]  │
 *   └───────────────────────────────────────────────┘
 *
 * ⭐ 当前设备由服务端判定 (isCurrent), ⛔ 前端不猜; 排第一, 没有登出按钮 (退出登录在个人信息页)。
 * ⭐ 「登出其它设备」二次确认: 第一次点变成「确认登出其它 N 台？」, 再点才执行。
 * ⭐ 设备名是后端从 User-Agent 解析的可读名称 (B0); 解析不出 / 旧会话为空时显示「未知设备」。
 * ⚠️ IP 只显示前两段: 这一页常被投屏 / 截图, 完整 IP 没有给用户带来额外信息。
 */
import { useState } from "react";
import { Monitor, Smartphone } from "lucide-react";
import { useFormatter, useNow, useTranslations } from "next-intl";
import { listSessions, revokeOtherSessions, revokeSession } from "@/api/v2/generated/auth/auth";
import type { SessionItem } from "@/api/v2/generated/model";
import { SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { Badge } from "@/components/me/Badge";
import { PageHeader } from "@/components/shell/PageHeader";
import { toast } from "@/store/toastStore";

const FOLD = 8;
const maskIp = (ip?: string) => {
  if (!ip) return "";
  const v4 = ip.split(".");
  if (v4.length === 4) return `${v4[0]}.${v4[1]}.x.x`;
  const v6 = ip.split(":");
  return v6.length > 2 ? `${v6[0]}:${v6[1]}:…` : ip;
};
const isPhone = (label?: string) => !!label && /iOS|iPadOS|Android/.test(label);

export default function SessionsPage() {
  const t = useTranslations("me.sessions");
  const format = useFormatter();
  const now = useNow({ updateInterval: 60_000 });
  const [round, setRound] = useState(0);
  const [armed, setArmed] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [gone, setGone] = useState<Set<number>>(new Set());
  const { state, reload } = useSection(async () => (await listSessions()).items, round);

  const list = (state.status === "loaded" ? state.data : [])
    .filter((s) => !gone.has(s.id))
    .sort((a, b) => Number(b.isCurrent) - Number(a.isCurrent) || Date.parse(b.lastActiveAt ?? "") - Date.parse(a.lastActiveAt ?? ""));
  const others = list.filter((s) => !s.isCurrent).length;
  const shown = expanded ? list : list.slice(0, FOLD);

  async function revokeOne(s: SessionItem) {
    try {
      await revokeSession(s.id);
      setGone((g) => new Set(g).add(s.id));
      toast(t("revoked"));
    } catch {
      toast(t("failed"));
    }
  }
  async function revokeOthers() {
    if (!armed) return setArmed(true);
    try {
      const r = await revokeOtherSessions();
      toast(t("revokedOthers", { n: r?.revoked ?? others }));
      setArmed(false);
      setGone(new Set());
      setRound((n) => n + 1);
    } catch {
      toast(t("failed"));
    }
  }
  const date = (iso?: string | null) => (iso ? format.dateTime(new Date(iso), { month: "numeric", day: "numeric" }) : "—");

  return (
    <>
      <PageHeader
        title={t("title")}
        sub={state.status === "loaded" ? t("count", { n: list.length }) : undefined}
        actions={
          others > 0 ? (
            <button
              type="button"
              onClick={revokeOthers}
              onBlur={() => setArmed(false)}
              className={cn(
                "rounded-full border-[0.5px] px-4 py-1.5 text-caption",
                armed ? "border-warn bg-[color-mix(in_srgb,var(--warn)_12%,transparent)] font-semibold text-warn" : "border-line text-ink hover:bg-sunken",
              )}
            >
              {armed ? t("confirmOthers", { n: others }) : t("revokeOthers")}
            </button>
          ) : undefined
        }
      />
      <div className="flex flex-col gap-3">
        {state.status === "loading" && <div className="skeleton h-48 rounded-card" aria-busy />}
        {state.status === "failed" && <SectionFailure onRetry={reload} />}
        {state.status === "loaded" && (
          <section className="rounded-card border-[0.5px] border-line bg-raised p-2">
            <ul className="flex flex-col">
              {shown.map((s) => {
                const Icon = isPhone(s.deviceInfo) ? Smartphone : Monitor;
                const meta = [
                  maskIp(s.ipAddress),
                  s.lastActiveAt && t("lastActive", { when: format.relativeTime(new Date(s.lastActiveAt), now) }),
                  t("signedIn", { date: date(s.createdAt) }),
                  t("expires", { date: date(s.expiresAt) }),
                ].filter(Boolean);
                return (
                  <li key={s.id} className={cn("flex items-center gap-3.5 rounded-[10px] px-3 py-3", s.isCurrent && "bg-sunken")}>
                    <span className={cn("flex size-10 shrink-0 items-center justify-center rounded-full", s.isCurrent ? "bg-accent-soft text-accent-text" : "bg-sunken text-muted")}>
                      <Icon className="size-5" />
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                      <span className="flex items-center gap-2 text-row-title text-ink">
                        <span className="truncate">{s.deviceInfo || t("unknownDevice")}</span>
                        {s.isCurrent && <Badge tone="accent">{t("thisDevice")}</Badge>}
                      </span>
                      <span className="truncate text-card-sub text-faint">{meta.join(" · ")}</span>
                    </span>
                    {!s.isCurrent && (
                      <button type="button" onClick={() => revokeOne(s)} className="shrink-0 rounded-full border-[0.5px] border-line px-3 py-1 text-caption text-ink hover:bg-sunken">
                        {t("revoke")}
                      </button>
                    )}
                  </li>
                );
              })}
            </ul>
            {list.length > shown.length && (
              <button type="button" onClick={() => setExpanded(true)} className="w-full rounded-[10px] py-2.5 text-caption text-accent-text hover:bg-sunken">
                {t("showAll", { n: list.length - shown.length })}
              </button>
            )}
          </section>
        )}
      </div>
    </>
  );
}
