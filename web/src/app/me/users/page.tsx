"use client";

/**
 * 人员管理 (/me/users) —— B7-04, 只放基础的、与 iOS UserManagementPage 看齐 (用户 2026-10-10 裁定)。
 *
 *   人员管理  12 个账号 · 1 个封禁
 *   账号                         成人内容  内容管理  人员管理  状态
 *   (武) 武夏锋 [你] [全部]          ●        ●        ●       正常
 *   (B) bukahou  @x · 密码登录       [○]      [○]      [○]    [正常 ▾]
 *
 * 规则 (照 iOS, 是【界面呈现】; 后端只保证调用者有 user:manage、权限值在白名单内):
 *   · 自己那一行没有开关 —— 权限与状态要另一个管理员来改
 *   · 持 * 的账号: 权限不在界面上授撤, 只显示「全部」
 *   · 持「人员管理」的账号: 状态不在这里改 (先撤人员管理再封)
 *   · 状态二元: 正常 / 封禁; 封禁要二次确认 (会立刻踢下线), 解封不要
 *
 * ⭐ 接口: v2 原生 /api/v2/admin/users* (用户裁定选 B, ⛔ 不镜像 v1)。
 * ⭐ 开关乐观更新: 先变, 失败再变回来并提示 —— 与收藏按钮同一手感。
 * ⚠️ 账号数量是几十个量级: 一次翻完全部页再显示, 表头的「N 个账号」才是真的。
 */
import { useState } from "react";
import { useFormatter, useNow, useTranslations } from "next-intl";
import { grantUserPermission, listAdminUsers, revokeUserPermission, updateUserStatus } from "@/api/v2/generated/admin/admin";
import type { AdminUser } from "@/api/v2/generated/model";
import { SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { Badge } from "@/components/me/Badge";
import { PERMISSIONS, grants, type Permission } from "@/components/me/permissions";
import { PageHeader } from "@/components/shell/PageHeader";
import { useAuthStore, useHasPermission } from "@/store/authStore";
import { toast } from "@/store/toastStore";

async function loadAllUsers(): Promise<AdminUser[]> {
  const all: AdminUser[] = [];
  let cursor: string | undefined;
  do {
    const page = await listAdminUsers({ limit: 50, cursor });
    all.push(...page.items);
    cursor = page.nextCursor;
  } while (cursor);
  return all;
}

export default function UsersPage() {
  const t = useTranslations("me.users");
  const canManage = useHasPermission("user:manage");
  const me = useAuthStore((s) => s.user?.id);
  const { state, reload } = useSection(loadAllUsers);
  // 本页改动的覆盖层 (乐观更新): 不重拉整张表
  const [patch, setPatch] = useState<Record<string, Partial<AdminUser>>>({});

  if (!canManage) return <p className="py-16 text-center text-row-title text-muted">{t("forbidden")}</p>;

  const users = state.status === "loaded" ? state.data.map((u) => ({ ...u, ...patch[u.id] })) : [];
  const banned = users.filter((u) => u.status !== "active").length;
  const set = (id: string, p: Partial<AdminUser>) => setPatch((cur) => ({ ...cur, [id]: { ...cur[id], ...p } }));

  async function togglePerm(u: AdminUser, perm: Permission) {
    const on = !u.permissions.includes(perm);
    const before = u.permissions;
    set(u.id, { permissions: on ? [...before, perm] : before.filter((x) => x !== perm) });
    try {
      await (on ? grantUserPermission(u.id, perm) : revokeUserPermission(u.id, perm));
      toast(t(on ? "granted" : "revoked", { perm: t(`perm.${perm}`) }));
    } catch {
      set(u.id, { permissions: before });
      toast(t("failed"));
    }
  }

  async function setStatus(u: AdminUser, status: AdminUser["status"]) {
    const before = u.status;
    set(u.id, { status });
    try {
      await updateUserStatus(u.id, { status });
      toast(t(status === "active" ? "unbanned" : "banned"));
    } catch {
      set(u.id, { status: before });
      toast(t("failed"));
    }
  }

  return (
    <>
      <PageHeader
        title={t("title")}
        sub={state.status === "loaded" ? `${t("count", { n: users.length })} · ${banned ? t("bannedCount", { n: banned }) : t("allActive")}` : undefined}
      />
      <div className="flex flex-col gap-4">
        {state.status === "loading" && <div className="skeleton h-64 rounded-card" aria-busy />}
        {state.status === "failed" && <SectionFailure onRetry={reload} />}
        {state.status === "loaded" && (
          <section className="overflow-x-auto rounded-card border-[0.5px] border-line bg-raised">
            <table className="w-full min-w-[720px] border-collapse text-row-title">
              <thead>
                <tr className="border-b-[0.5px] border-line text-left text-caption text-faint">
                  <th className="px-4 py-3 font-normal">{t("account")}</th>
                  {PERMISSIONS.map((p) => (
                    <th key={p} className="px-3 py-3 text-center font-normal">
                      {t(`perm.${p}`)}
                    </th>
                  ))}
                  <th className="px-4 py-3 font-normal">{t("status")}</th>
                </tr>
              </thead>
              <tbody>
                {users.map((u) => (
                  <UserRow key={u.id} user={u} self={u.id === me} onToggle={(p) => togglePerm(u, p)} onStatus={(s) => setStatus(u, s)} />
                ))}
              </tbody>
            </table>
          </section>
        )}
        <ul className="flex list-disc flex-col gap-1 pl-5 text-caption text-faint">
          <li>{t("noteSelf")}</li>
          <li>{t("noteManager")}</li>
          <li>{t("noteStar")}</li>
        </ul>
      </div>
    </>
  );
}

function UserRow({
  user: u,
  self,
  onToggle,
  onStatus,
}: {
  user: AdminUser;
  self: boolean;
  onToggle: (p: Permission) => void;
  onStatus: (s: AdminUser["status"]) => void;
}) {
  const t = useTranslations("me.users");
  const tm = useTranslations("me");
  const format = useFormatter();
  const now = useNow({ updateInterval: 60_000 });
  const [armed, setArmed] = useState(false);
  // 授予「用户管理」要再点一次确认 (与封禁同一做法): 它让对方能改所有人的权限, 点错的代价最大
  const [armedGrant, setArmedGrant] = useState<Permission | null>(null);
  const star = u.permissions.includes("*");
  const manager = grants(u.permissions, "user:manage");
  const name = u.name || u.username || t("unnamed");
  const active = u.status === "active";
  const sub = [
    u.username ? `@${u.username}` : u.email,
    t(u.authType === "federated" ? "federated" : "password"),
    u.lastLoginAt ? t("lastLogin", { when: format.relativeTime(new Date(u.lastLoginAt), now) }) : t("neverLoggedIn"),
  ].filter(Boolean);

  return (
    <tr className={cn("border-b-[0.5px] border-hairline last:border-b-0", self && "bg-sunken/60")}>
      <td className="px-4 py-3">
        <span className="flex items-center gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-full bg-sunken text-caption font-semibold text-ink">
            {u.avatarUrl ? <img src={u.avatarUrl} alt="" className="size-full object-cover" /> : name.slice(0, 1).toUpperCase()}
          </span>
          <span className="flex min-w-0 flex-col">
            <span className="flex items-center gap-1.5">
              <b className="truncate font-semibold text-ink">{name}</b>
              {self && <Badge>{t("you")}</Badge>}
              {star && <Badge tone="accent">{t("all")}</Badge>}
            </span>
            <small className="truncate text-card-sub text-faint">{sub.join(" · ")}</small>
          </span>
        </span>
      </td>
      {PERMISSIONS.map((p) => {
        const on = grants(u.permissions, p);
        return (
          <td key={p} className="px-3 py-3 text-center">
            {self || star ? (
              <span
                title={self ? t("noteSelf") : t("noteStar")}
                className={cn("inline-block size-2.5 rounded-full", on ? "bg-cta-fill" : "border border-line")}
                aria-label={on ? t("on") : t("off")}
              />
            ) : armedGrant === p ? (
              <button
                type="button"
                autoFocus
                onClick={() => (setArmedGrant(null), onToggle(p))}
                onBlur={() => setArmedGrant(null)}
                className="rounded-full border-[0.5px] border-warn bg-[color-mix(in_srgb,var(--warn)_12%,transparent)] px-3 py-1 text-caption font-semibold text-warn"
              >
                {t("confirmGrant")}
              </button>
            ) : (
              <button
                type="button"
                role="switch"
                aria-checked={on}
                aria-label={t(`perm.${p}`)}
                onClick={() => (!on && p === "user:manage" ? setArmedGrant(p) : onToggle(p))}
                // 开关用主操作色 (浅色黑 / 深色白, 设计稿), ⛔ 不用琥珀 —— 琥珀留给「正在进行」的事
                className={cn("relative inline-flex h-5 w-9 items-center rounded-full transition-colors", on ? "bg-cta-fill" : "bg-line")}
              >
                <span className={cn("absolute size-4 rounded-full shadow transition-transform", on ? "translate-x-[18px] bg-cta-ink" : "translate-x-0.5 bg-white")} />
              </button>
            )}
          </td>
        );
      })}
      <td className="px-4 py-3">
        {self || manager ? (
          <span className={active ? "text-muted" : "text-warn"}>{tm(`status.${u.status}`)}</span>
        ) : active ? (
          <button
            type="button"
            onClick={() => (armed ? (setArmed(false), onStatus("banned")) : setArmed(true))}
            onBlur={() => setArmed(false)}
            className={cn(
              "rounded-full border-[0.5px] px-3 py-1 text-caption",
              armed ? "border-warn bg-[color-mix(in_srgb,var(--warn)_12%,transparent)] font-semibold text-warn" : "border-line text-ink hover:bg-sunken",
            )}
          >
            {armed ? t("confirmBan") : `${tm("status.active")} ▾`}
          </button>
        ) : (
          // 解封不确认: 它是把人放回来, 点错了再封一次即可
          <button type="button" onClick={() => onStatus("active")} className="rounded-full border-[0.5px] border-warn px-3 py-1 text-caption text-warn hover:bg-sunken">
            {tm(`status.${u.status}`)} · {t("unban")}
          </button>
        )}
      </td>
    </tr>
  );
}
