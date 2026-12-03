"use client";

/**
 * 一类作品的卡片墙: 筛选行 (子分类 / 主演 / 题材 [+ 右边的排序切换]) + 滚到底自动加载的网格。
 * 视频分类页的非「推荐」视图与私密的分类页共用; 列表从哪条端点取、卡长什么样, 全看领域配置 (TypeSource)。
 *
 * ⭐ 选了题材或主演时按维度筛 (顺序由后端定), 排序切换不起作用, 就不显示。
 */
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Seg, gridColumns, type LoadPage, type SegItem } from "@/components/desk";
import { PosterGrid } from "@/components/video/PosterGrid";
import { releasedDivider, releasedSubtitleParts } from "@/components/video/cardSubtitle";
import { FacetChips, TagChips, type HrefPatch } from "./Filters";
import { InfiniteRows } from "./VoiceRows";
import type { TypeSource } from "./domain";
import s from "./Browse.module.css";

const PAGE_SIZE = 40;

/** 不筛选时整类按什么顺序列 */
export type WallOrder = "latest" | "released" | "rated";

interface TypeWallProps {
  src: TypeSource;
  order: WallOrder;
  tag: number | null;
  facetValue?: string | null;
  sub?: string | null;
  href: HrefPatch;
  /** 题材胶囊 (缺省出) */
  chips?: boolean;
  /** 点题材时网址里一起改的项 (如动画切到「按题材」视图) */
  tagPatch?: Record<string, string | null>;
  /** 排序切换 (放在题材那一行的右边) */
  sort?: { items: SegItem[]; value: string };
  /** 横版卡一行三张的大卡 */
  big?: boolean;
  /** 网格前面再放的东西 */
  before?: ReactNode;
}

export function TypeWall({ src, order, tag, facetValue = null, sub = null, href, chips = true, tagPatch, sort, big, before }: TypeWallProps) {
  const t = useTranslations("browse");
  const filtered = tag !== null || facetValue !== null;
  const sortSeg = sort && !filtered ? <Seg items={sort.items} value={sort.value} label={t("sort.label")} /> : undefined;

  let loadPage: LoadPage;
  let key: string;
  let byRelease = false;
  if (tag !== null) {
    loadPage = (cursor) => src.byTag({ tagId: tag, limit: PAGE_SIZE, cursor });
    key = `tag-${tag}`;
  } else if (facetValue !== null && src.facet) {
    const facet = src.facet;
    loadPage = (cursor) => facet.byValue({ value: facetValue, limit: PAGE_SIZE, cursor });
    key = `facet-${facetValue}`;
  } else if (order === "released" && src.released) {
    const list = src.released;
    loadPage = (cursor) => list({ limit: PAGE_SIZE, cursor });
    key = "released";
    byRelease = true;
  } else if (order === "rated" && src.rated) {
    const list = src.rated;
    loadPage = (cursor) => list({ limit: PAGE_SIZE, cursor });
    key = "rated";
  } else {
    loadPage = (cursor) => src.latest({ limit: PAGE_SIZE, cursor, sub: sub ?? undefined });
    key = `latest-${sub ?? ""}`;
  }

  return (
    <>
      {src.subFilters?.length ? (
        <div className={s.filters}>
          <Seg
            value={sub ?? "all"}
            label={t("typeHeading")}
            items={[{ key: "all", label: t("sub.all"), href: href({ sub: null, tag: null }) }, ...src.subFilters.map((f) => ({ key: f.value, label: t(`sub.${f.labelKey}`), href: href({ sub: f.value, tag: null }) }))]}
          />
        </div>
      ) : null}
      {src.facet && <FacetChips src={src} value={facetValue} href={href} />}
      {chips ? <TagChips src={src} sub={sub} tag={tag} href={href} tagPatch={tagPatch} aside={sortSeg} /> : sortSeg && <div className={s.bar}>{sortSeg}</div>}
      {before}
      {src.homeAs === "rows" ? (
        <InfiniteRows key={key} loadPage={loadPage} />
      ) : (
        <PosterGrid
          key={key}
          skeletonType={src.mediaType}
          shape={src.card}
          big={big}
          columns={gridColumns(src.mediaType)}
          loadPage={loadPage}
          subtitleFor={byRelease ? (c) => releasedSubtitleParts(c, t) : undefined}
          dividerBefore={byRelease ? (prev, c) => releasedDivider(prev, c, t) : undefined}
        />
      )}
    </>
  );
}
