"use client";

/**
 * 需要权限的页面外壳 —— 没权限时说清楚【为什么看不到】, ⛔ 不给白页也不假装内容为空。
 *
 * ⚠️ 为什么页面本身也要判: 导航里没权限的人看不到入口, 但手输网址照样能打开这个页面。
 *   此时若只是让接口 403, 页面会显示成"加载失败"或"这里什么都没有", 两种都是在说假话。
 * ⚠️ 这是【渲染判断】不是门禁: 真正的门禁在网关 (成人前缀 / admin 前缀 + handler 内的判断)。
 */
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { usePermissions } from "./usePermissions";

export function RequirePermission({ perm, children }: { perm: string; children: ReactNode }) {
  const t = useTranslations("permission");
  const can = usePermissions();
  if (can(perm)) return <>{children}</>;
  return (
    <div className="mx-auto flex max-w-md flex-col items-center gap-2 px-6 py-24 text-center">
      <p className="font-serif text-section font-extrabold text-ink">{t("title")}</p>
      <p className="text-caption text-muted">{t("hint")}</p>
    </div>
  );
}
