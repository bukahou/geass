"use client";

/**
 * 分类页的头部: 这一类今天的代表作 (/browse/{type}/spotlight) 铺底 + 特大的类名 + 数量 + 一句说明 + 视图页签。
 * ⭐ 「推荐」与剧集用大的 (右下有「画面来自」), 其余视图用矮的。代表作取不到就画没有图的头部, ⛔ 不为它报错。
 * ⭐ 头部挂在页面最上面、换视图时不重建 —— 底图不会每切一次页签就闪一下。
 */
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { useMediaTypeLabel, useSection } from "@/components/desk";
import { PageHero } from "@/components/shell/PageHero";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { loadSpotlight } from "../catalog";
import { categoryViews, viewHref, type ViewKey } from "./views";

export function CategoryHero({ type, view, sub }: { type: MediaType; view: ViewKey; sub?: ReactNode }) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const n = counts?.get(type);
  const { state } = useSection<MediaCard | null>(() => loadSpotlight(type));
  const feature = state.status === "loaded" ? state.data : null;
  const tabs = categoryViews(type).tabs.map((key) => ({ key, label: t(`views.${key}`), href: viewHref(type, key) }));
  return (
    <PageHero
      title={typeLabel(type)}
      count={n !== undefined ? t("worksN", { n }) : undefined}
      sub={sub}
      feature={feature}
      tabs={tabs.length ? tabs : undefined}
      tab={view}
      small={view !== "home" && view !== "all"}
    />
  );
}
