"use client";

/**
 * 「我」—— 第七阶段才完整做 (收藏 / 在追 / 历史 / 片单 / 设备 / 用户管理)。
 *
 * ⚠️ 这一阶段就必须有的只有账号那一块: 没有它, 登录之后【没有任何地方能退出登录】,
 *   也没有地方切中日文。其余用占位说明它将来回答什么。
 */
import { useRouter } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { revokeSession } from "@/api/auth";
import { useAuthStore } from "@/store/authStore";
import { useSetLocale } from "@/i18n/LocaleClientProvider";
import { locales, localeNames, type Locale } from "@/i18n/config";
import { DeskCard, ScopeChip } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";

export default function MePage() {
  const t = useTranslations("me");
  const tabs = useTranslations("tabs");
  const placeholder = useTranslations("placeholder");
  const router = useRouter();
  const locale = useLocale() as Locale;
  const setLocale = useSetLocale();
  const user = useAuthStore((s) => s.user);
  const refreshToken = useAuthStore((s) => s.refreshToken);
  const logout = useAuthStore((s) => s.logout);

  async function onLogout() {
    await revokeSession(refreshToken);
    logout();
    router.replace("/login");
  }

  return (
    <>
      <PageHeader title={tabs("me")} />
      <div className="mx-auto flex max-w-xl flex-col gap-2.5 p-2.5">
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
            <button
              type="button"
              onClick={onLogout}
              className="self-start rounded-full border-[0.5px] border-line px-4 py-1.5 text-caption text-warn hover:bg-sunken"
            >
              {t("logout")}
            </button>
          </div>
        </DeskCard>
        <p className="px-2 py-6 text-center text-caption text-muted">
          {placeholder("me.answers")} · {placeholder("pending")}
        </p>
      </div>
    </>
  );
}
