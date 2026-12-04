"use client";

/**
 * 私密分类页的头部: 这一类今天的代表作 (/browse/{type}/spotlight) 的一张横版图贴右 + 特大的类名 + 数量 + 一句 + 视图页签。
 * ⭐ 「推荐」用大的 (右下「画面来自」), 其余视图与没有页签的类 (短剧) 用矮的。代表作取不到就画没有图的头部, ⛔ 不为它报错。
 * ⭐ 横版图: 竖版海报类用第一张剧照 (backdropUrl), 横版类用封面 (本来就是 16:9) —— 按领域配置的卡片样子分, 不按类型名。
 * ⭐ 推荐视图那一句是年份跨度 (/browse/{type}/years 的头尾, 后端排好的升序), 其余视图说明顺序。
 */
import { useTranslations } from "next-intl";
import { getSpotlight, listYearCounts } from "@/api/v2/generated/browse/browse";
import type { MediaCard } from "@/api/v2/generated/model";
import { useMediaTypeLabel, useSection } from "@/components/desk";
import type { TypeSource } from "@/components/browse/domain";
import { useFacetName } from "@/components/browse/facetName";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { yearSpan } from "../cards/Tiles";
import { PrivateHead } from "../heads/PrivateHead";
import { categoryViews, viewHref, type PrivateView } from "./views";

export function CategoryHead({ src, view }: { src: TypeSource; view: PrivateView }) {
  const t = useTranslations("private");
  const tb = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const facetName = useFacetName();
  const type = src.mediaType;
  const n = useLibraryCounts()?.get(type);
  const big = view === "home";
  const spot = useSection<MediaCard | null>(() => getSpotlight(type).then((c) => c ?? null, () => null));
  // 换视图时头部不重建 (底图不闪); 年份只在「推荐」那一句里用, 切回「推荐」时再取
  const years = useSection(() => (src.released && view === "home" ? listYearCounts(type).then((r) => r?.items ?? [], () => []) : Promise.resolve([])), view === "home" ? 1 : 0);
  const feature = spot.state.status === "loaded" ? spot.state.data : null;
  const image = feature ? (src.card === "wide" ? feature.coverUrl : (feature.backdropUrl ?? feature.coverUrl)) : undefined;
  const ys = years.state.status === "loaded" ? years.state.data : [];
  const span = ys.length ? yearSpan(ys[0].year, ys[ys.length - 1].year) : "";
  const sub = view === "home" ? (span ? t("yearsSpan", { span }) : undefined) : t(`viewHint.${view}`);
  const label = (v: PrivateView) => (t.has(`viewsOf.${type}.${v}`) ? t(`viewsOf.${type}.${v}`) : t.has(`views.${v}`) ? t(`views.${v}`) : facetName(type, v));
  const tabs = categoryViews(type).tabs.map((key) => ({ key, label: label(key), href: viewHref(type, key) }));
  return (
    <PrivateHead
      eyebrow={t("title")}
      title={typeLabel(type)}
      count={n !== undefined ? tb("worksN", { n }) : undefined}
      sub={sub}
      images={image ? [image] : undefined}
      feature={big ? feature : null}
      tabs={tabs}
      tab={view}
      small={!big}
    />
  );
}
