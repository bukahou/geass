"use client";

/**
 * 分类页的「推荐」视图: 一排排片架 + 图块。
 *
 *   动画  本季新番 → 评分前十 → 哪一年哪一季 → 作品最多的三个题材各一排 → 工作室 8 → 全部题材
 *   电影  最新上映 → 评分前十 → 三个题材各一排 → 导演 8 → 全部题材
 *
 * ⭐ 每块各打自己那条端点、各自成败; 顺序与内容都由后端定 (评分榜、作品最多的题材 / 工作室 / 导演)。
 */
import { useTranslations } from "next-intl";
import { listRatedByType, queryAnimeV2 } from "@/api/v2/generated/browse/browse";
import type { FacetField, MediaType } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { LoadedShelf, itemsOf } from "../LoadedShelf";
import { SeasonShelf } from "../SeasonShelf";
import { TileRow } from "../TileRow";
import { TopTenShelf } from "../TopTenShelf";
import { loadReleased, loadTags } from "../catalog";
import { facetTiles, loadTopFacets, tagTiles } from "../tiles";
import { TagShelves } from "./TagShelves";
import { Timeline } from "./Timeline";
import { viewHref } from "./views";

export function AnimeRecommend() {
  const t = useTranslations("browse");
  return (
    <>
      <SeasonShelf first more={{ label: t("seasonAll"), href: viewHref("anime", "season") }} />
      <TopTenShelf title={t("top10")} more={{ label: t("fullChart"), href: viewHref("anime", "rating") }} mediaType="anime" load={() => queryAnimeV2({ order: "rating_desc", limit: 10 })} />
      <Timeline />
      <TagShelves mediaType="anime" shape="poster" />
      <PeopleTiles mediaType="anime" field="studio" />
      <AllTagTiles mediaType="anime" />
    </>
  );
}

export function MovieRecommend() {
  const t = useTranslations("browse");
  return (
    <>
      <LoadedShelf
        first
        head={{ title: t("views.released"), sub: t("viewHint.movie.released"), more: { label: t("all"), href: viewHref("movie", "released") } }}
        mediaType="movie"
        shape="landscape"
        load={() => loadReleased("movie")}
        cardsOf={itemsOf}
      />
      <TopTenShelf title={t("top10")} more={{ label: t("fullChart"), href: viewHref("movie", "rating") }} mediaType="movie" load={() => listRatedByType("movie", { limit: 10 })} />
      <TagShelves mediaType="movie" shape="landscape" />
      <PeopleTiles mediaType="movie" field="director" />
      <AllTagTiles mediaType="movie" />
    </>
  );
}

/** 工作室 / 导演: 作品最多的 8 位, 一行四块 */
function PeopleTiles({ mediaType, field }: { mediaType: MediaType; field: FacetField }) {
  const t = useTranslations("browse");
  const role = t(`role.${field}`);
  return <TileRow title={role} sub={t(`peopleSub.${field}`)} four skeleton={8} load={() => loadTopFacets(mediaType, field)} tilesOf={(items) => facetTiles(mediaType, field, items, role, t)} />;
}

function AllTagTiles({ mediaType }: { mediaType: MediaType }) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  return <TileRow title={t("allTags")} sub={(n) => t("tagsN", { n })} load={() => loadTags(mediaType)} tilesOf={(tags) => tagTiles(mediaType, tags, typeLabel(mediaType), t)} />;
}
