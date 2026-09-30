"use client";

/**
 * 「我」—— 账号设置 + 个人入口的汇总。
 *
 * ⭐ 宽屏上个人入口在头像菜单里; 窄屏没有头像菜单 (底栏只有"我"), 所以这一页
 *   同时承担"个人入口列表"的角色 —— 两处用同一份 ME_LINKS, 不会一边多一边少。
 */
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ChevronRight } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { revokeSession } from "@/api/auth";
import { useAuthStore } from "@/store/authStore";
import { useSetLocale } from "@/i18n/LocaleClientProvider";
import { locales, localeNames, type Locale } from "@/i18n/config";
import { DeskCard, ScopeChip } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";
import { ME_LINKS } from "@/components/shell/routes";
import { usePermissions } from "@/components/shell/usePermissions";

export default function MePage() {
  const t = useTranslations("me");
  const nav = useTranslations("nav");
  const router = useRouter();
  const locale = useLocale() as Locale;
  const setLocale = useSetLocale();
  const user = useAuthStore((s) => s.user);
  const refreshToken = useAuthStore((s) => s.refreshToken);
  const logout = useAuthStore((s) => s.logout);
  const can = usePermissions();

  async function onLogout() {
    await revokeSession(refreshToken);
    logout();
    router.replace("/login");
  }

  // 「设置」就是本页, 不在列表里重复出现
  const links = ME_LINKS.filter((l) => l.key !== "settings" && (!l.requires || can(l.requires)));

  return (
    <>
      <PageHeader title={nav("me")} />
      <div className="mx-auto flex max-w-xl flex-col gap-2.5 p-4">
        <DeskCard title={t("account")}>
          <div className="flex flex-col gap-3">
            <div className="flex flex-col">
              <span className="text-row-title font-semibold text-ink">{user?.name || user?.username}</span>
              <span className="font-mono text-numeric text-faint">@{user?.username}</span>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-caption text-muted">{t("language")}</span>
              {locales.map((l) => (
                <ScopeChip key={l} selected={l === locale} onClick={() => setLocale(l)}>
                  {localeNames[l]}
                </ScopeChip>
              ))}
            </div>
          </div>
        </DeskCard>

        <DeskCard title={t("mine")} bodyClassName="px-0 pb-1">
          <ul>
            {links.map((l) => (
              <li key={l.key}>
                <Link
                  href={l.href}
                  className="flex items-center justify-between border-t-[0.5px] border-hairline px-3 py-3 text-row-title text-ink hover:bg-sunken"
                >
                  {t(`links.${l.key}`)}
                  <ChevronRight className="size-4 text-faint" />
                </Link>
              </li>
            ))}
          </ul>
        </DeskCard>

        <button
          type="button"
          onClick={onLogout}
          className="self-start rounded-full border-[0.5px] border-line px-4 py-1.5 text-caption text-warn hover:bg-sunken"
        >
          {t("logout")}
        </button>
      </div>
    </>
  );
}
