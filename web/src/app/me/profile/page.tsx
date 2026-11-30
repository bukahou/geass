"use client";

/**
 * 个人信息 (/me/profile) —— 只读: v2 契约没有修改资料 / 头像的端点。
 *
 *   ┌ (头像) 名字 @username [正常] ┐  ┌ 权限 · 邮箱 (已验证) · 注册日期 · 登录设备 N 台 ›
 *   └─────────────────────────────┘  │ 语言 [中文|日本語]                 [退出登录]
 *
 * ⭐ 资料取自 GET /me/profile (不读 store 里登录时的快照: 权限可能已被管理员改过), 取到就顺手写回 store。
 * ⭐ 明暗在顶栏切, 这里不重复放。
 */
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useFormatter, useLocale, useTranslations } from "next-intl";
import { revokeSession } from "@/api/auth";
import { listSessions } from "@/api/v2/generated/auth/auth";
import { getMyProfile } from "@/api/v2/generated/me/me";
import { Badge, BlockSkeleton, Button, Seg, SectionFailure, useSection } from "@/components/desk";
import { PERMISSIONS, grants } from "@/components/me/permissions";
import { useSetLocale } from "@/i18n/LocaleClientProvider";
import { locales, localeNames, type Locale } from "@/i18n/config";
import { useAuthStore } from "@/store/authStore";
import { applyProfile } from "@/components/shell/useProfileSync";
import { THEME_CHOICES, useTheme } from "@/components/shell/theme";
import s from "@/components/me/Me.module.css";

export default function ProfilePage() {
  const t = useTranslations("me");
  const format = useFormatter();
  const router = useRouter();
  const locale = useLocale() as Locale;
  const setLocale = useSetLocale();
  const nav = useTranslations("nav");
  const theme = useTheme();
  const refreshToken = useAuthStore((st) => st.refreshToken);
  const logout = useAuthStore((st) => st.logout);
  const { state, reload } = useSection(async () => {
    const [profile, sessions] = await Promise.all([getMyProfile(), listSessions().catch(() => null)]);
    applyProfile(profile);
    return { profile, sessionCount: sessions?.items.length };
  });

  async function onLogout() {
    await revokeSession(refreshToken);
    logout();
    router.replace("/");
  }

  if (state.status === "loading") return <BlockSkeleton height={260} />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  const { profile: p, sessionCount } = state.data;
  const name = p.name || p.username;
  const permLabels = p.permissions.includes("*") ? [t("perm.all")] : PERMISSIONS.filter((k) => grants(p.permissions, k)).map((k) => t(`perm.${k}`));

  return (
    <>
      <div className={s.prof}>
        <section className={`${s.tile} ${s.me}`}>
          <span className={s.avatar} aria-hidden>
            {p.avatarUrl ? <img src={p.avatarUrl} alt="" /> : [...name][0]?.toUpperCase()}
          </span>
          <h2>{name}</h2>
          <p>@{p.username}</p>
          {p.status === "active" ? <Badge tone="soft">{t("status.active")}</Badge> : <Badge tone="danger">{t(`status.${p.status === "banned" ? "banned" : "inactive"}`)}</Badge>}
        </section>
        <section className={s.tile}>
          <dl className={s.kv}>
            <dt>{t("profile.name")}</dt>
            <dd>{p.name || "—"}</dd>
            <dt>{t("profile.permissions")}</dt>
            <dd>{permLabels.length ? permLabels.map((l) => <Badge key={l}>{l}</Badge>) : t("profile.noPermissions")}</dd>
            <dt>{t("profile.email")}</dt>
            <dd>
              {p.email || "—"}
              {p.email && <Badge tone={p.emailVerified ? "ok" : "danger"}>{t(p.emailVerified ? "profile.verified" : "profile.unverified")}</Badge>}
            </dd>
            <dt>{t("profile.createdAt")}</dt>
            <dd>{p.createdAt ? format.dateTime(new Date(p.createdAt), { year: "numeric", month: "long", day: "numeric" }) : "—"}</dd>
            <dt>{t("links.sessions")}</dt>
            <dd>
              {sessionCount !== undefined && t("profile.deviceCount", { n: sessionCount })}
              <Link href="/me/sessions">{t("profile.manage")}</Link>
            </dd>
            <dt>{t("language")}</dt>
            <dd>
              <Seg label={t("language")} value={locale} items={locales.map((l) => ({ key: l, label: localeNames[l], onClick: () => setLocale(l) }))} />
            </dd>
            <dt>{t("theme")}</dt>
            <dd>
              <Seg label={t("theme")} value={theme.choice} items={THEME_CHOICES.map((c) => ({ key: c, label: nav(`themeShort.${c}`), onClick: () => theme.choose(c) }))} />
            </dd>
          </dl>
          <div className={s.foot}>
            <Button size="sm" onClick={onLogout}>
              {t("logout")}
            </Button>
          </div>
        </section>
      </div>
      <p className={s.fine}>{t("profile.readonly")}</p>
    </>
  );
}
