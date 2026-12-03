"use client";

/**
 * 「这个地址下没有东西」—— 整屏的剧照墙 + 404 + 回首页 / 搜一下。
 *
 * ⭐ 地址不存在 (app/not-found.tsx) 与资源不存在 (片单 / 作品 / 题材, 后端 not_found) 共用这一个样子。
 *   放在外壳的主区里、页头之前用: 它自己顶到屏幕四边, 也自己声明「现在在哪」与不要页脚。
 */
import Link from "next/link";
import { Search } from "lucide-react";
import { useTranslations } from "next-intl";
import { useCrumbs } from "@/components/shell/chrome";
import { useSearchUi } from "@/components/shell/searchUi";
import { cn } from "@/components/desk/cn";
import { GateWall, gateStyles as s } from "./GateWall";

export function NotFoundView() {
  const t = useTranslations("notFound");
  const openSearch = useSearchUi((st) => st.setOpen);
  useCrumbs([{ label: t("crumb") }]);
  return (
    <GateWall className={s.nf}>
      <span className={s.k404} aria-hidden>
        404
      </span>
      <h1>{t("title")}</h1>
      <p>{t("hint")}</p>
      <div className={s.acts}>
        <Link href="/" className={cn(s.btn, s.pri)}>
          {t("home")}
        </Link>
        <button type="button" className={cn(s.btn, s.glass)} onClick={() => openSearch(true)}>
          <Search aria-hidden />
          {t("search")}
        </button>
      </div>
    </GateWall>
  );
}
