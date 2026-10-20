"use client";

/**
 * 个人信息 (/me) —— 只读: v2 契约没有修改资料 / 头像的端点 (B7-02)。
 *
 *   ┌ (武) 名字 ───────────────────────┐
 *   │      @username  [账号正常] [成人内容] │
 *   └─────────────────────────────────┘
 *   用户名 / 显示名 / 邮箱 (已验证) / 注册于 / 权限 / 登录设备 N 台 · 管理 ›
 *   语言 [中文] [日本語]                 [退出登录]
 *
 * ⭐ 资料取自 GET /me/profile (不读 store 里登录时的快照: 权限可能已被管理员改过)。
 * ⭐ 手机底栏的「我」落在这里, 所以语言切换与退出登录也在这一页。
 */
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useFormatter, useLocale, useTranslations } from "next-intl";
import { revokeSession } from "@/api/auth";
import { listSessions } from "@/api/v2/generated/auth/auth";
import { getMyProfile } from "@/api/v2/generated/me/me";
import { ScopeChip, SectionFailure, useSection } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";
import { PERMISSIONS, grants } from "@/components/me/permissions";
import { Badge } from "@/components/me/Badge";
import { useSetLocale } from "@/i18n/LocaleClientProvider";
import { locales, localeNames, type Locale } from "@/i18n/config";
import { useAuthStore } from "@/store/authStore";
import { applyProfile } from "@/components/shell/useProfileSync";

export default function ProfilePage() {
  const t = useTranslations("me");
  const format = useFormatter();
  const router = useRouter();
  const locale = useLocale() as Locale;
  const setLocale = useSetLocale();
  const refreshToken = useAuthStore((s) => s.refreshToken);
  const logout = useAuthStore((s) => s.logout);
  const { state, reload } = useSection(async () => {
    const [profile, sessions] = await Promise.all([getMyProfile(), listSessions().catch(() => null)]);
    applyProfile(profile); // 取到了最新资料就顺手写回 (权限可能已被管理员改过)
    return { profile, sessionCount: sessions?.items.length };
  });

  async function onLogout() {
    await revokeSession(refreshToken);
    logout();
    router.replace("/login");
  }

  const body = (() => {
    if (state.status === "loading") return <div className="skeleton h-40 rounded-card" aria-busy />;
    if (state.status === "failed") return <SectionFailure onRetry={reload} />;
    const { profile: p, sessionCount } = state.data;
    const name = p.name || p.username;
    const permLabels = p.permissions.includes("*")
      ? [t("perm.all")]
      : PERMISSIONS.filter((k) => grants(p.permissions, k)).map((k) => t(`perm.${k}`));
    const rows: [string, React.ReactNode][] = [
      [t("profile.username"), p.username],
      [t("profile.name"), p.name || "—"],
      [
        t("profile.email"),
        p.email ? (
          <>
            {p.email} <Badge tone={p.emailVerified ? "ok" : "warn"}>{t(p.emailVerified ? "profile.verified" : "profile.unverified")}</Badge>
          </>
        ) : (
          "—"
        ),
      ],
      [t("profile.createdAt"), p.createdAt ? format.dateTime(new Date(p.createdAt), { year: "numeric", month: "long", day: "numeric" }) : "—"],
      [t("profile.permissions"), permLabels.length ? permLabels.join(t("profile.listSep")) : t("profile.noPermissions")],
      [
        t("links.sessions"),
        <>
          {sessionCount !== undefined && t("profile.deviceCount", { n: sessionCount })}{" "}
          <Link href="/me/sessions" className="text-accent-text hover:underline">
            {t("profile.manage")}
          </Link>
        </>,
      ],
    ];
    return (
      <>
        <section className="flex items-center gap-5 rounded-card border-[0.5px] border-line bg-raised p-5">
          <span className="flex size-[72px] shrink-0 items-center justify-center overflow-hidden rounded-full bg-sunken font-serif text-[28px] font-black text-ink">
            {p.avatarUrl ? <img src={p.avatarUrl} alt="" className="size-full object-cover" /> : name.slice(0, 1).toUpperCase()}
          </span>
          <div className="flex min-w-0 flex-col gap-1.5">
            <h2 className="truncate font-serif text-[24px] font-black text-ink">{name}</h2>
            <span className="font-mono text-numeric text-faint">@{p.username}</span>
            <div className="flex flex-wrap gap-1.5">
              {p.status === "active" ? <Badge tone="ok">{t("status.active")}</Badge> : <Badge tone="warn">{t(`status.${p.status === "banned" ? "banned" : "inactive"}`)}</Badge>}
              {permLabels.map((l) => (
                <Badge key={l}>{l}</Badge>
              ))}
            </div>
          </div>
        </section>
        <section className="rounded-card border-[0.5px] border-line bg-raised p-5">
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-3 text-row-title">
            {rows.map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="text-faint">{k}</dt>
                <dd className="min-w-0 break-words text-ink">{v}</dd>
              </div>
            ))}
          </dl>
        </section>
      </>
    );
  })();

  return (
    <>
      <PageHeader title={t("links.profile")} />
      <div className="flex flex-col gap-4">
        {body}
        <section className="flex flex-wrap items-center gap-2 rounded-card border-[0.5px] border-line bg-raised p-5">
          <span className="text-caption text-muted">{t("language")}</span>
          {locales.map((l) => (
            <ScopeChip key={l} selected={l === locale} onClick={() => setLocale(l)}>
              {localeNames[l]}
            </ScopeChip>
          ))}
          <span className="flex-1" />
          <button type="button" onClick={onLogout} className="rounded-full border-[0.5px] border-line px-4 py-1.5 text-caption text-warn hover:bg-sunken">
            {t("logout")}
          </button>
        </section>
        <p className="text-caption text-faint">{t("profile.readonly")}</p>
      </div>
    </>
  );
}
