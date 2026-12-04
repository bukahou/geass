"use client";

/**
 * 一类作品的卡片墙: 筛选行 (额外维度 / 题材) + 滚到底自动加载的网格。
 * 视频分类页的非「推荐」视图与私密分类页的墙视图共用; 列表从哪条端点取、卡长什么样, 全看领域配置 (TypeSource)。
 *
 * ⭐ 选了题材或维度值时按维度筛 (顺序由后端定); 不筛选时按 order (哪种顺序是一个视图, 由页面的页签切换)。
 * ⭐ 音声不走这里 (没有封面, 是行列表), 见 private/voice。
 */
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { LoadPage } from "@/components/desk";
import { PosterGrid } from "@/components/video/PosterGrid";
import { releasedDivider, releasedSubtitleParts } from "@/components/video/cardSubtitle";
import { FacetChips, TagChips, type HrefPatch } from "./Filters";
import type { TypeSource } from "./domain";

const PAGE_SIZE = 40;

/** 不筛选时整类按什么顺序列 */
export type WallOrder = "latest" | "released" | "rated";

interface TypeWallProps {
  src: TypeSource;
  order: WallOrder;
  tag: number | null;
  facetValue?: string | null;
  href: HrefPatch;
  /** 题材胶囊 (缺省出) */
  chips?: boolean;
  /** 点题材时网址里一起改的项 (如动画切到「按题材」视图) */
  tagPatch?: Record<string, string | null>;
  /** 横版卡一行三张的大卡 */
  big?: boolean;
  /** 网格前面再放的东西 */
  before?: ReactNode;
}

export function TypeWall({ src, order, tag, facetValue = null, href, chips = true, tagPatch, big, before }: TypeWallProps) {
  const t = useTranslations("browse");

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
    loadPage = (cursor) => src.latest({ limit: PAGE_SIZE, cursor });
    key = "latest";
  }

  return (
    <>
      {src.facet && <FacetChips src={src} value={facetValue} href={href} />}
      {chips && <TagChips src={src} tag={tag} href={href} tagPatch={tagPatch} />}
      {before}
      <PosterGrid
        key={key}
        skeletonType={src.mediaType}
        shape={src.card}
        big={big}
        loadPage={loadPage}
        subtitleFor={byRelease ? (c) => releasedSubtitleParts(c, t) : undefined}
        dividerBefore={byRelease ? (prev, c) => releasedDivider(prev, c, t) : undefined}
      />
    </>
  );
}
