"use client";

/**
 * 还没做的 tab —— 说明它【将来回答什么】, ⛔ 不留白页。真理源: iOS `DeskTabPlaceholder`。
 *
 * ⭐ 白页让人以为坏了; 一句"这里将来回答什么"让人知道这是计划中的空位。
 * ⚠️ 每个 tab 做完时连同这个占位一起换掉, ⛔ 不要让占位与真页面并存。
 */
import { useTranslations } from "next-intl";
import { PageHeader } from "./PageHeader";

export function TabPlaceholder({ tab }: { tab: "library" | "music" | "diary" | "me" }) {
  const t = useTranslations("placeholder");
  const tabs = useTranslations("tabs");
  return (
    <>
      <PageHeader title={tabs(tab)} />
      <div className="mx-auto flex max-w-md flex-col items-center gap-2 px-6 py-20 text-center">
        <p className="font-serif text-section font-extrabold text-ink">{t(`${tab}.answers`)}</p>
        <p className="text-caption text-muted">{t("pending")}</p>
      </div>
    </>
  );
}
