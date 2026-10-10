"use client";

/**
 * 右下角浮动按钮: 「换一换」(只在登记了的页面出现) + 回顶部。
 *
 * ⭐ 「换一换」不认识任何页面: 页面通过 window 事件 "geass:swap-available" 登记自己, 点击时广播 "geass:swap"。
 *   这样首页 / 私密首页想要就登记, 其他页面不出现 —— 外壳里没有 if (pathname === "/")。
 */
import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import { ArrowUp, RefreshCw } from "lucide-react";

export function FloatDock() {
  const t = useTranslations("nav");
  const pathname = usePathname();
  const [swappable, setSwappable] = useState(false);
  useEffect(() => {
    setSwappable(false);
  }, [pathname]);
  useEffect(() => {
    const on = () => setSwappable(true);
    window.addEventListener("geass:swap-available", on);
    return () => window.removeEventListener("geass:swap-available", on);
  }, []);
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
      <button type="button" onClick={() => window.scrollTo({ top: 0, behavior: "smooth" })} aria-label={t("toTop")}>
        <ArrowUp className="size-4" />
        <span>{t("toTop")}</span>
      </button>
    </div>
  );
}
