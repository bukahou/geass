/**
 * 图块的数据: 题材 (/browse/{type}/tags 的 imageUrl) 与工作室 / 导演 (/browse/{type}/top-facets)。
 * ⭐ 配图、顺序、数量都是后端给的; 这里只把它们排成图块要的样子, 点下去去哪 (题材 → 分类页的题材筛选, 人 → 维度页)。
 */
import { listTopFacetValues } from "@/api/v2/generated/browse/browse";
import type { FacetField, FacetValueCount, MediaType, TagCount } from "@/api/v2/generated/model";
import { videoDomain } from "@/components/browse/domains";
import { facetHref } from "@/components/shell/routes";
import type { Tile } from "./TileRow";

type Translate = (key: string, values?: Record<string, string | number>) => string;

/** 题材图块: 副文案「动画 · 78 部」 */
export function tagTiles(mediaType: MediaType, tags: TagCount[], typeName: string, t: Translate): Tile[] {
  return tags.map((tag) => ({
    key: `${mediaType}-${tag.id}`,
    title: tag.name,
    sub: t("tileSub", { kind: typeName, n: tag.count }),
    href: videoDomain.browseHref(mediaType, { tag: tag.id }),
    imageUrl: tag.imageUrl,
  }));
}

/** 作品最多的前几位工作室 / 导演 */
export const loadTopFacets = async (mediaType: MediaType, field: FacetField, limit = 8): Promise<FacetValueCount[]> =>
  (await listTopFacetValues(mediaType, { field, limit }))?.items ?? [];

/** 工作室 / 导演图块: 副文案「工作室 · 6 部」, 点了进维度页 */
export function facetTiles(mediaType: MediaType, field: FacetField, items: FacetValueCount[], roleName: string, t: Translate): Tile[] {
  return items.map((x) => ({
    key: x.value,
    title: x.value,
    sub: t("tileSub", { kind: roleName, n: x.count }),
    href: facetHref(mediaType, field, x.value, roleName),
    imageUrl: x.imageUrl,
  }));
}
