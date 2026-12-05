"use client";

/**
 * 私密分类页的「推荐」视图 —— 每类排哪几块只在下面这张表里 (设计稿第 5 节), 渲染只认块的种类:
 *   AV    最新发布 → 主演 → 最新入库 → 作品最多的三个题材各一排 → 厂牌 8 → 全部题材
 *   里番  最新发布 → 系列 → 最新入库 → 三个题材各一排 → 制作 8 → 全部题材
 *   3D    最新发布 → 工作室 8 → 作品最多的两个系列各一排 (卡片标「第 N 集」) → 最新入库 → 全部题材
 * ⭐ 每块各打自己那条端点、各自成败; 顺序与内容都由后端定 (题材 / 厂牌 / 系列按作品数, 系列一排按卷号)。
 */
import { useTranslations } from "next-intl";
import { browseByFacet } from "@/api/v2/generated/browse/browse";
import type { FacetField, MediaType } from "@/api/v2/generated/model";
import { SectionFailure, ShelfRow, useSection } from "@/components/desk";
import type { TypeSource } from "@/components/browse/domain";
import { useFacetName } from "@/components/browse/facetName";
import { facetHref } from "@/components/shell/routes";
import { LoadedShelf, itemsOf } from "@/components/video/LoadedShelf";
import { CardModeContext } from "../cards/cardMode";
import { FacetRail, loadFacetValues, type FacetLook } from "../sections/FacetRail";
import { AllTags, TagRows } from "../sections/TagSections";
import { categoryViews, viewHref, type PrivateView } from "./views";

type Block =
  | { kind: "list"; order: "released" | "recent" }
  | { kind: "facet"; field: FacetField; look: FacetLook; limit: number }
  | { kind: "tagRows"; rows: number }
  | { kind: "seriesRows"; rows: number }
  | { kind: "allTags" };

const RECIPES: Partial<Record<MediaType, Block[]>> = {
  av: [{ kind: "list", order: "released" }, { kind: "facet", field: "actress", look: "people", limit: 16 }, { kind: "list", order: "recent" }, { kind: "tagRows", rows: 3 }, { kind: "facet", field: "maker", look: "tiles", limit: 8 }, { kind: "allTags" }],
  uraanime: [{ kind: "list", order: "released" }, { kind: "facet", field: "series", look: "series", limit: 16 }, { kind: "list", order: "recent" }, { kind: "tagRows", rows: 3 }, { kind: "facet", field: "maker", look: "tiles", limit: 8 }, { kind: "allTags" }],
  threed: [{ kind: "list", order: "released" }, { kind: "facet", field: "studio", look: "tiles", limit: 8 }, { kind: "seriesRows", rows: 2 }, { kind: "list", order: "recent" }, { kind: "allTags" }],
};

const RAIL = 18;

export function Recommend({ src }: { src: TypeSource }) {
  return (
    <>
      {(RECIPES[src.mediaType] ?? []).map((block, i) => (
        <RecommendBlock key={i} src={src} block={block} first={i === 0} />
      ))}
    </>
  );
}

function RecommendBlock({ src, block, first }: { src: TypeSource; block: Block; first: boolean }) {
  const t = useTranslations("private");
  const facetName = useFacetName();
  const type = src.mediaType;
  const tabs = categoryViews(type).tabs;
  /** 「全部」去这一类里对应的视图; 没有那个视图时去最接近的一墙 */
  const moreTo = (view: PrivateView) => viewHref(type, tabs.includes(view) ? view : "released");
  switch (block.kind) {
    case "list": {
      const load = block.order === "released" && src.released ? src.released : src.latest;
      return (
        <LoadedShelf
          first={first}
          head={{ title: t(`views.${block.order}`), sub: t(`viewHint.${block.order}`), more: { label: t("home.all"), href: moreTo(block.order) } }}
          mediaType={type}
          shape={src.card}
          load={() => load({ limit: RAIL })}
          cardsOf={itemsOf}
        />
      );
    }
    case "facet": {
      const name = facetName(type, block.field);
      const more = tabs.includes(block.field as PrivateView) ? { label: t("allOf", { name }), href: viewHref(type, block.field as PrivateView) } : undefined;
      return <FacetRail mediaType={type} field={block.field} look={block.look} limit={block.limit} head={{ title: name, sub: t("home.byWorks"), more }} />;
    }
    case "tagRows":
      return <TagRows mediaType={type} rows={block.rows} />;
    case "seriesRows":
      return <SeriesRows src={src} rows={block.rows} />;
    case "allTags":
      return <AllTags mediaType={type} />;
  }
}

/** 作品最多的几个系列各一排 (按卷号正序, 卡片标出第几集) */
function SeriesRows({ src, rows }: { src: TypeSource; rows: number }) {
  const t = useTranslations("private");
  const tb = useTranslations("browse");
  const type = src.mediaType;
  const { state, reload } = useSection(() => loadFacetValues(type, "series", rows));
  if (state.status === "failed")
    return (
      <ShelfRow title={t("seriesHeading")} noArrows>
        <SectionFailure onRetry={reload} />
      </ShelfRow>
    );
  if (state.status !== "loaded") return null;
  return (
    <CardModeContext.Provider value={{ volume: true }}>
      {state.data.map((x) => (
        <LoadedShelf
          key={x.value}
          head={{ title: x.value, sub: t("seriesSub", { n: x.count }), more: { label: tb("all"), href: facetHref(type, "series", x.value) } }}
          mediaType={type}
          shape={src.card}
          load={() => browseByFacet({ mediaType: type, field: "series", value: x.value, limit: RAIL })}
          cardsOf={itemsOf}
        />
      ))}
    </CardModeContext.Provider>
  );
}
