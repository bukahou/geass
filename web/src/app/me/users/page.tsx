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
import { Badge, BlockSkeleton, Button, SectionEmpty, SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { PERMISSIONS, grants, type Permission } from "@/components/me/permissions";
import s from "@/components/me/Me.module.css";
import { useMeHero } from "@/components/me/meHero";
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
  const me = useAuthStore((st) => st.user?.id);
  const { state, reload } = useSection(loadAllUsers);
  // 本页改动的覆盖层 (乐观更新): 不重拉整张表
  const [patch, setPatch] = useState<Record<string, Partial<AdminUser>>>({});
  const users = state.status === "loaded" ? state.data.map((u) => ({ ...u, ...patch[u.id] })) : [];
  const banned = users.filter((u) => u.status !== "active").length;
  useMeHero(
    state.status === "loaded" && canManage
      ? { count: t("countShort", { n: users.length }), sub: banned ? t("bannedCount", { n: banned }) : t("allActive") }
      : {},
  );

  if (!canManage)
    return (
      <div className={s.body}>
        <SectionEmpty title={t("forbidden")} />
      </div>
    );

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
    <div className={s.body}>
      {state.status === "loading" && <BlockSkeleton height={300} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && (
        <div className={s.tableWrap}>
          <table className={s.tbl}>
            <thead>
              <tr>
                <th>{t("account")}</th>
                {PERMISSIONS.map((p) => (
                  <th key={p} className={s.c}>
                    {t(`perm.${p}`)}
                  </th>
                ))}
                <th>{t("status")}</th>
              </tr>
            </thead>
            <tbody>
              {users.map((u) => (
                <UserRow key={u.id} user={u} self={u.id === me} onToggle={(p) => togglePerm(u, p)} onStatus={(x) => setStatus(u, x)} />
              ))}
            </tbody>
          </table>
        </div>
      )}
      <ul className={s.notes}>
        <li>{t("noteSelf")}</li>
        <li>{t("noteManager")}</li>
        <li>{t("noteStar")}</li>
      </ul>
    </div>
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
    <tr className={cn(self && s.self)}>
      <td>
        <span className={s.user}>
          <span className={s.av}>{u.avatarUrl ? <img src={u.avatarUrl} alt="" /> : name.slice(0, 1).toUpperCase()}</span>
          <span style={{ minWidth: 0 }}>
            <b>
              <span>{name}</span>
              {self && <Badge tone="line">{t("you")}</Badge>}
              {star && <Badge tone="soft">{t("all")}</Badge>}
            </b>
            <small>{sub.join(" · ")}</small>
          </span>
        </span>
      </td>
      {PERMISSIONS.map((p) => {
        const on = grants(u.permissions, p);
        return (
          <td key={p} className={s.c}>
            {self || star ? (
              <span title={self ? t("noteSelf") : t("noteStar")} className={cn(s.dot, on && s.on)} aria-label={on ? t("on") : t("off")} />
            ) : armedGrant === p ? (
              <Button variant="danger" size="sm" autoFocus onBlur={() => setArmedGrant(null)} onClick={() => (setArmedGrant(null), onToggle(p))}>
                {t("confirmGrant")}
              </Button>
            ) : (
              <button
                type="button"
                role="switch"
                aria-checked={on}
                aria-label={t(`perm.${p}`)}
                className={s.tgl}
                onClick={() => (!on && p === "user:manage" ? setArmedGrant(p) : onToggle(p))}
              />
            )}
          </td>
        );
      })}
      <td>
        {self || manager ? (
          <Badge tone={active ? "ok" : "danger"}>{tm(`status.${u.status}`)}</Badge>
        ) : active ? (
          <Button variant={armed ? "danger" : "glass"} size="sm" onBlur={() => setArmed(false)} onClick={() => (armed ? (setArmed(false), onStatus("banned")) : setArmed(true))}>
            {armed ? t("confirmBan") : t("ban")}
          </Button>
        ) : (
          <span style={{ display: "inline-flex", gap: 8, alignItems: "center" }}>
            <Badge tone="danger">{tm(`status.${u.status}`)}</Badge>
            <Button size="sm" onClick={() => onStatus("active")}>
              {t("unban")}
            </Button>
          </span>
        )}
      </td>
    </tr>
  );
}
