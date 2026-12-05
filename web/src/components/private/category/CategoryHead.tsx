"use client";

/**
 * 私密分类页的头部: 这一类今天的代表作 (/browse/{type}/spotlight) 的一条剧照贴右 + 特大的类名 + 数量 + 一句 + 视图页签。
 * ⭐ 「推荐」用大的 (右下「画面来自」), 其余视图与没有页签的类 (短剧) 用矮的。代表作取不到就画没有图的头部, ⛔ 不为它报错。
 * ⭐ 右边那一条: 竖版海报类排代表作的前 5 张剧照, 横版类排封面 (本来就是 16:9) + 前 2 张剧照; 没有剧照时一张横版图
 *   —— 按领域配置的卡片样子分, 不按类型名。剧照由代表作接口一并给 (stillUrls)。
 * ⭐ 那一句的数都是后端给的 (同一次 /browse/library 的这一段): 「111 位主演 · 72 家厂牌 · 2003 – 2026 年」;
 *   维度与顺序由后端定 (facetTotals), 年份跨度是 firstYear / lastYear。其余视图说明顺序。
 */
import { useTranslations } from "next-intl";
import { getSpotlight } from "@/api/v2/generated/browse/browse";
import type { SpotlightCard } from "@/api/v2/generated/model";
import { useMediaTypeLabel, useSection } from "@/components/desk";
import type { TypeSource } from "@/components/browse/domain";
import { useFacetName } from "@/components/browse/facetName";
import { useLibraryCounts, useLibrarySection } from "@/components/shell/useLibraryCounts";
import { yearSpan } from "../cards/Tiles";
import { PrivateHead } from "../heads/PrivateHead";
import { categoryViews, viewHref, type PrivateView } from "./views";

/** 右边那一条排几张剧照 (竖版海报类 5 张; 横版类封面 + 2 张) */
const STRIP = { jacket: 5, wide: 2 };

export function CategoryHead({ src, view }: { src: TypeSource; view: PrivateView }) {
  const t = useTranslations("private");
  const tb = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const facetName = useFacetName();
  const type = src.mediaType;
  const n = useLibraryCounts()?.get(type);
  const section = useLibrarySection(type);
  const big = view === "home";
  const spot = useSection<SpotlightCard | null>(() => getSpotlight(type).then((c) => c ?? null, () => null));
  const feature = spot.state.status === "loaded" ? spot.state.data : null;
  const stills = feature?.stillUrls ?? [];
  const wide = src.card === "wide";
  const images = !feature
    ? undefined
    : wide
      ? [feature.coverUrl, ...stills.slice(0, STRIP.wide)].filter(Boolean)
      : stills.length
        ? stills.slice(0, STRIP.jacket)
        : [feature.backdropUrl ?? feature.coverUrl].filter(Boolean);
  const totals = (section?.facetTotals ?? []).map((x) => t(`facetTotal.${x.field}`, { n: x.count, name: facetName(type, x.field) }));
  const span = yearSpan(section?.firstYear, section?.lastYear);
  // 推荐: 维度计数 + 年份跨度; 没有页签的类 (短剧, 视图 all): 维度计数 + 顺序说明; 其余视图: 顺序说明
  const parts = view === "home" ? [...totals, span && t("yearsSpan", { span })] : view === "all" ? [...totals, t("viewHint.all")] : [t(`viewHint.${view}`)];
  const sub = parts.filter(Boolean).join(" · ") || undefined;
  const label = (v: PrivateView) => (t.has(`viewsOf.${type}.${v}`) ? t(`viewsOf.${type}.${v}`) : t.has(`views.${v}`) ? t(`views.${v}`) : facetName(type, v));
  const tabs = categoryViews(type).tabs.map((key) => ({ key, label: label(key), href: viewHref(type, key) }));
  return (
    <PrivateHead
      eyebrow={t("title")}
      title={typeLabel(type)}
      count={n !== undefined ? tb("worksN", { n }) : undefined}
      sub={sub}
      ambient={stills[0]}
      images={images}
      feature={big ? feature : null}
      tabs={tabs}
      tab={view}
      small={!big}
    />
  );
}
