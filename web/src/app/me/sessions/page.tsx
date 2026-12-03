"use client";

/**
 * 登录设备 (/me/sessions) —— B7-03。
 *
 *   (头部: 登录设备 5 台)
 *   ┌───────────────────────────────────────────────┐
 *   │ 🖥 Chrome · macOS  [这台]                       │
 *   │    203.0.x.x · 最近活跃 3 分钟前 · 登录 10/8 · 到期 11/7 │
 *   │ 📱 Geass iOS                           [退出]  │
 *   └───────────────────────────────────────────────┘
 *   [退出其它设备]  IP 只显示前两段; 超过 8 台时折叠
 *
 * ⭐ 当前设备由服务端判定 (isCurrent), ⛔ 前端不猜; 排第一, 没有退出按钮 (退出登录在头像菜单 / 个人信息)。
 * ⭐ 「退出其它设备」二次确认: 第一次点变成「确认退出其它 N 台？」, 再点才执行。
 * ⭐ 设备名是后端从 User-Agent 解析的可读名称 (B0); 解析不出 / 旧会话为空时显示「未知设备」。
 * ⚠️ IP 只显示前两段: 这一页常被投屏 / 截图, 完整 IP 没有给用户带来额外信息。
 */
import { useState } from "react";
import { Monitor, Smartphone } from "lucide-react";
import { useFormatter, useNow, useTranslations } from "next-intl";
import { listSessions, revokeOtherSessions, revokeSession } from "@/api/v2/generated/auth/auth";
import type { SessionItem } from "@/api/v2/generated/model";
import { Badge, BlockSkeleton, Button, SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import s from "@/components/me/Me.module.css";
import { useMeHero } from "@/components/me/meHero";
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
  useMeHero({ count: state.status === "loaded" ? t("countShort", { n: state.data.filter((x) => !gone.has(x.id)).length }) : undefined });

  const list = (state.status === "loaded" ? state.data : [])
    .filter((x) => !gone.has(x.id))
    .sort((a, b) => Number(b.isCurrent) - Number(a.isCurrent) || Date.parse(b.lastActiveAt ?? "") - Date.parse(a.lastActiveAt ?? ""));
  const others = list.filter((x) => !x.isCurrent).length;
  const shown = expanded ? list : list.slice(0, FOLD);

  async function revokeOne(item: SessionItem) {
    try {
      await revokeSession(item.id);
      setGone((g) => new Set(g).add(item.id));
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
    <div className={s.body}>
      {state.status === "loading" && <BlockSkeleton height={220} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && (
        <ul className={s.devs}>
          {shown.map((item) => {
            const Icon = isPhone(item.deviceInfo) ? Smartphone : Monitor;
            const meta = [
              maskIp(item.ipAddress),
              item.lastActiveAt && t("lastActive", { when: format.relativeTime(new Date(item.lastActiveAt), now) }),
              t("signedIn", { date: date(item.createdAt) }),
              t("expires", { date: date(item.expiresAt) }),
            ].filter(Boolean);
            return (
              <li key={item.id} className={cn(s.dev, item.isCurrent && s.cur)}>
                <span className={s.ic}>
                  <Icon />
                </span>
                <span style={{ minWidth: 0 }}>
                  <b>
                    <span>{item.deviceInfo || t("unknownDevice")}</span>
                    {item.isCurrent && <Badge tone="soft">{t("thisDevice")}</Badge>}
                  </b>
                  <small>{meta.join(" · ")}</small>
                </span>
                {!item.isCurrent && (
                  <Button size="sm" onClick={() => revokeOne(item)}>
                    {t("revoke")}
                  </Button>
                )}
              </li>
            );
          })}
          {list.length > shown.length && (
            <li>
              <button type="button" className={s.more} onClick={() => setExpanded(true)}>
                {t("showAll", { n: list.length - shown.length })}
              </button>
            </li>
          )}
        </ul>
      )}
      {state.status === "loaded" && (
        <div className={s.foot}>
          {others > 0 && (
            <Button variant={armed ? "danger" : "glass"} size="sm" onBlur={() => setArmed(false)} onClick={revokeOthers}>
              {armed ? t("confirmOthers", { n: others }) : t("revokeOthers")}
            </Button>
          )}
          <span className={s.hint}>{t("hint", { n: FOLD })}</span>
        </div>
      )}
    </div>
  );
}
