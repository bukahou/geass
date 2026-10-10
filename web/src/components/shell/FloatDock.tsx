"use client";

/**
 * 右下角浮动按钮: 「换一换」(只在登记了的页面出现) + 回顶部。
 *
 * ⭐ 「换一换」不认识任何页面: 页面经 swapStore 登记自己 (挂载登记、卸载撤销), 点击时广播 "geass:swap"。
 *   这样首页 / 私密首页想要就登记, 其他页面不出现 —— 外壳里没有 if (pathname === "/")。
 */
import { smoothOrInstant } from "@/components/desk";
import { useSwapStore } from "@/store/swapStore";
import { useTranslations } from "next-intl";
import { ArrowUp, RefreshCw } from "lucide-react";

export function FloatDock() {
  const t = useTranslations("nav");
  const swappable = useSwapStore((s) => s.owners > 0);
  return (
    <div className="float-dock">
      {swappable && (
        <button type="button" className="swap-pill" onClick={() => window.dispatchEvent(new Event("geass:swap"))}>
          <RefreshCw className="size-4" />
          {[...t("swap")].map((ch, i) => (
            <span key={i}>{ch}</span>
          ))}
        </button>
      )}
      <button type="button" onClick={() => window.scrollTo({ top: 0, behavior: smoothOrInstant() })} aria-label={t("toTop")}>
        <ArrowUp className="size-4" />
        <span>{t("toTop")}</span>
      </button>
    </div>
  );
}
