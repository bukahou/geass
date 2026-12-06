"use client";

/**
 * 主演 / 系列 / 厂牌 / 工作室 —— 都来自 /browse/{type}/top-facets (顺序、部数、配图、年份跨度都是后端给的)。
 *   people  人像图块 (主演)          series  系列的一叠 (里番)          tiles  图块 (厂牌 / 制作 / 工作室)
 * 片架 (FacetRail) 与目录视图 (FacetDirectory) 共用同一份取数与画法; 加载出同形占位, 失败只重试这一段, 空了整段不出现。
 */
import { useEffect, useRef, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { listTopFacetValues } from "@/api/v2/generated/browse/browse";
import type { FacetField, FacetValueCount, MediaType } from "@/api/v2/generated/model";
import { BlockSkeleton, ChipRow, ImageTile, ImageTileGrid, ScopeChip, SectionFailure, Shelf, ShelfRow, useInfinitePages, useSection } from "@/components/desk";
import { facetHref } from "@/components/shell/routes";
import { useFacetName } from "@/components/browse/facetName";
import { PersonTile, SeriesStack } from "../cards/Tiles";
import s from "./Sections.module.css";

export type FacetLook = "people" | "series" | "tiles";

/** 目录视图一页取多少 (后端一页上限 200); 取值多于一页时按 nextCursor 滚到底续取 */
export const DIRECTORY_LIMIT = 200;

export const loadFacetValues = (mediaType: MediaType, field: FacetField, limit: number) =>
  listTopFacetValues(mediaType, { field, limit }).then((r) => r?.items ?? []);

type Head = { title: ReactNode; sub?: ReactNode; more?: { label: string; href: string }; first?: boolean };

/** 一排: 人像图块 / 系列一叠横排可翻; 图块一行四块 */
export function FacetRail({ mediaType, field, look, limit, head }: { mediaType: MediaType; field: FacetField; look: FacetLook; limit: number; head: Head }) {
  const { state, reload } = useSection(() => loadFacetValues(mediaType, field, limit));
  if (state.status === "loaded" && state.data.length === 0) return null;
  const items = state.status === "loaded" ? state.data : null;
  return (
    <ShelfRow title={head.title} sub={head.sub} more={head.more} first={head.first} noArrows={look === "tiles" || !items}>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : look === "tiles" ? (
        <FacetTiles mediaType={mediaType} field={field} items={items} skeleton={limit} />
      ) : (
        <Shelf
          items={(items ?? Array.from({ length: 10 }, (_, i) => i)) as (FacetValueCount | number)[]}
          cols={look === "people" ? "people" : "jacket"}
          itemKey={(x) => (typeof x === "number" ? x : x.value)}
          renderItem={(x) => (typeof x === "number" ? <TileSkeleton look={look} /> : <FacetItem mediaType={mediaType} field={field} look={look} item={x} />)}
        />
      )}
    </ShelfRow>
  );
}

/**
 * 目录视图: 全部的人像图块 / 系列 (网格), 或 图块 24 + 其余胶囊。
 * ⭐ 取值可能多于一页 (系列已近 200): 按服务端的 nextCursor 滚到底续取 (与卡片列表的无限滚动同一套规则)。
 * ⚠️ 换类型 / 维度要换 key 重建 (调用方负责), 列表不会自己重置。
 */
export function FacetDirectory({ mediaType, field, look }: { mediaType: MediaType; field: FacetField; look: FacetLook }) {
  const { items, status, fetchNext } = useInfinitePages<FacetValueCount>((cursor) =>
    listTopFacetValues(mediaType, { field, limit: DIRECTORY_LIMIT, cursor }).then((r) => ({ items: r?.items ?? [], nextCursor: r?.nextCursor })),
  );
  const sentinel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "800px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  const shown = status === "loading" && items.length === 0 ? null : items;
  return (
    <>
      {look === "tiles" ? (
        <TilesAndChips mediaType={mediaType} field={field} items={shown} />
      ) : (
        <div className={look === "people" ? s.people : s.jackets}>
          {(shown ?? Array.from({ length: 16 }, (_, i) => i)).map((x) =>
            typeof x === "number" ? <TileSkeleton key={x} look={look} /> : <FacetItem key={x.value} mediaType={mediaType} field={field} look={look} item={x} />,
          )}
        </div>
      )}
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "failed" && <SectionFailure onRetry={fetchNext} />}
    </>
  );
}

function FacetItem({ mediaType, field, look, item }: { mediaType: MediaType; field: FacetField; look: FacetLook; item: FacetValueCount }) {
  return look === "series" ? <SeriesStack mediaType={mediaType} item={item} /> : <PersonTile mediaType={mediaType} field={field} item={item} />;
}

function TileSkeleton({ look }: { look: FacetLook }) {
  return <i className={s.sk} style={{ aspectRatio: look === "people" ? "3 / 4.1" : "379 / 538" }} aria-hidden />;
}

/** 图块: 名字 + 「厂牌 · 12 部」, 配图后端给 */
export function FacetTiles({ mediaType, field, items, skeleton = 8 }: { mediaType: MediaType; field: FacetField; items: FacetValueCount[] | null; skeleton?: number }) {
  const t = useTranslations("browse");
  const facetName = useFacetName();
  const role = facetName(mediaType, field);
  return (
    <ImageTileGrid four>
      {items
        ? items.map((x) => <ImageTile key={x.value} href={facetHref(mediaType, field, x.value)} title={x.value} sub={t("tileSub", { kind: role, n: x.count })} imageUrl={x.imageUrl} />)
        : Array.from({ length: skeleton }, (_, i) => (
            <div key={i} style={{ aspectRatio: "16 / 7" }} aria-hidden>
              <BlockSkeleton height="100%" />
            </div>
          ))}
    </ImageTileGrid>
  );
}

const TILE_HEAD = 24;

function TilesAndChips({ mediaType, field, items }: { mediaType: MediaType; field: FacetField; items: FacetValueCount[] | null }) {
  const facetName = useFacetName();
  const rest = items?.slice(TILE_HEAD) ?? [];
  return (
    <>
      <FacetTiles mediaType={mediaType} field={field} items={items?.slice(0, TILE_HEAD) ?? null} skeleton={TILE_HEAD} />
      {rest.length > 0 && (
        <div className={s.more}>
          <ChipRow label={facetName(mediaType, field)}>
            {rest.map((x) => (
              <ScopeChip key={x.value} href={facetHref(mediaType, field, x.value)} count={x.count}>
                {x.value}
              </ScopeChip>
            ))}
          </ChipRow>
        </div>
      )}
    </>
  );
}
