"use client";

/**
 * 题材的几种排法 —— 清单都来自 /browse/{type}/tags (后端按作品数排好、带配图), ⛔ 前端不排、不数。
 *   QuickTags  首页一行胶囊 (AV 6、里番 5)
 *   TagRows    作品最多的几个题材各一排 (分类页「推荐」)
 *   TagTiles   图块 (首页「按题材逛」)
 *   AllTags    全部题材: 图块 10 + 其余胶囊
 * ⭐ 点题材 = 这一类能按题材筛的那个视图 (privateDomain.browseHref(type, { tag }))。名字取不到 (空串) 的跳过。
 */
import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { browseByFacet, listMediaTags } from "@/api/v2/generated/browse/browse";
import type { MediaType, TagCount } from "@/api/v2/generated/model";
import { BlockSkeleton, ChipRow, ImageTile, ImageTileGrid, ScopeChip, SectionFailure, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { LoadedShelf, itemsOf } from "@/components/video/LoadedShelf";
import s from "./Sections.module.css";

const RAIL = 16;
const TAG_LIMIT = 50;

export const loadPrivateTags = async (mediaType: MediaType, limit = TAG_LIMIT): Promise<TagCount[]> =>
  ((await listMediaTags(mediaType, { limit }))?.items ?? []).filter((x) => x.name);

const tagHref = (mediaType: MediaType, tag: TagCount) => privateDomain.browseHref(mediaType, { tag: tag.id });

/** 首页的一行题材胶囊: 每组前面写类型名 */
export function QuickTags({ groups }: { groups: { mediaType: MediaType; n: number }[] }) {
  const typeLabel = useMediaTypeLabel();
  const { state } = useSection(() => Promise.all(groups.map((g) => loadPrivateTags(g.mediaType, g.n))));
  if (state.status !== "loaded") return <div className={s.quick} aria-hidden />;
  return (
    <div className={s.quick}>
      {groups.map((g, i) =>
        state.data[i].length ? (
          <span key={g.mediaType} className={s.qgroup}>
            <b>{typeLabel(g.mediaType)}</b>
            {state.data[i].map((tag) => (
              <Link key={tag.id} href={tagHref(g.mediaType, tag)} className={s.qc}>
                {tag.name}
                <ChevronRight aria-hidden />
              </Link>
            ))}
          </span>
        ) : null,
      )}
    </div>
  );
}

/** 作品最多的几个题材各一排 */
export function TagRows({ mediaType, rows = 3 }: { mediaType: MediaType; rows?: number }) {
  const t = useTranslations("browse");
  const shape = sourceOf(privateDomain, mediaType)?.card;
  const { state, reload } = useSection(() => loadPrivateTags(mediaType, rows));
  if (state.status === "failed")
    return (
      <ShelfRow title={t("tagHeading")} noArrows>
        <SectionFailure onRetry={reload} />
      </ShelfRow>
    );
  if (state.status !== "loaded") return null;
  return (
    <>
      {state.data.map((tag) => (
        <LoadedShelf
          key={tag.id}
          head={{ title: tag.name, sub: t("worksN", { n: tag.count }), more: { label: t("all"), href: tagHref(mediaType, tag) } }}
          mediaType={mediaType}
          shape={shape}
          load={() => browseByFacet({ mediaType, field: "tag", value: String(tag.id), limit: RAIL })}
          cardsOf={itemsOf}
        />
      ))}
    </>
  );
}

function Tiles({ mediaType, tags }: { mediaType: MediaType; tags: TagCount[] }) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  return (
    <>
      {tags.map((tag) => (
        <ImageTile key={`${mediaType}-${tag.id}`} href={tagHref(mediaType, tag)} title={tag.name} sub={t("tileSub", { kind: typeLabel(mediaType), n: tag.count })} imageUrl={tag.imageUrl} />
      ))}
    </>
  );
}

function TileSkeletons({ n }: { n: number }) {
  return (
    <>
      {Array.from({ length: n }, (_, i) => (
        <div key={i} style={{ aspectRatio: "16 / 8" }} aria-hidden>
          <BlockSkeleton height="100%" />
        </div>
      ))}
    </>
  );
}

/** 题材图块 (几类各取前几个, 排在同一个网格里) */
export function TagTiles({ title, sub, groups }: { title: string; sub?: string; groups: { mediaType: MediaType; n: number }[] }) {
  const { state, reload } = useSection(() => Promise.all(groups.map((g) => loadPrivateTags(g.mediaType, g.n))));
  if (state.status === "loaded" && state.data.every((x) => !x.length)) return null;
  return (
    <ShelfRow title={title} sub={sub} noArrows>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : (
        <ImageTileGrid>
          {state.status === "loaded" ? groups.map((g, i) => <Tiles key={g.mediaType} mediaType={g.mediaType} tags={state.data[i]} />) : <TileSkeletons n={10} />}
        </ImageTileGrid>
      )}
    </ShelfRow>
  );
}

const ALL_TILES = 10;

/** 全部题材: 图块 10 + 其余胶囊 (带部数) */
export function AllTags({ mediaType }: { mediaType: MediaType }) {
  const t = useTranslations("browse");
  const { state, reload } = useSection(() => loadPrivateTags(mediaType));
  if (state.status === "loaded" && state.data.length === 0) return null;
  const tags = state.status === "loaded" ? state.data : [];
  return (
    <ShelfRow title={t("allTags")} sub={state.status === "loaded" ? t("tagsN", { n: tags.length }) : undefined} noArrows>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : (
        <>
          <ImageTileGrid>{state.status === "loaded" ? <Tiles mediaType={mediaType} tags={tags.slice(0, ALL_TILES)} /> : <TileSkeletons n={ALL_TILES} />}</ImageTileGrid>
          {tags.length > ALL_TILES && (
            <div className={s.more}>
              <ChipRow label={t("allTags")}>
                {tags.slice(ALL_TILES).map((tag) => (
                  <ScopeChip key={tag.id} href={tagHref(mediaType, tag)} count={tag.count}>
                    {tag.name}
                  </ScopeChip>
                ))}
              </ChipRow>
            </div>
          )}
        </>
      )}
    </ShelfRow>
  );
}
