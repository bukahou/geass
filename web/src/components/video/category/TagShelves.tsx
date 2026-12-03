"use client";

/**
 * 作品最多的几个题材各一排 (分类页「推荐」): 题材清单的前几个 (后端按作品数排好), 每排取这个题材的作品。
 * ⭐ 题材清单取不到时在一排的位置说、能重试; 某个题材的那排各自成败。
 */
import { useTranslations } from "next-intl";
import { browseByFacet } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { SectionFailure, ShelfRow, useSection } from "@/components/desk";
import type { CardShape } from "@/components/browse/domain";
import { videoDomain } from "@/components/browse/domains";
import { LoadedShelf, itemsOf } from "../LoadedShelf";
import { loadTags } from "../catalog";

const ROWS = 3;
const RAIL = 14;

export function TagShelves({ mediaType, shape }: { mediaType: MediaType; shape: CardShape }) {
  const t = useTranslations("browse");
  const { state, reload } = useSection(() => loadTags(mediaType));
  if (state.status === "failed")
    return (
      <ShelfRow title={t("tagHeading")} noArrows>
        <SectionFailure onRetry={reload} />
      </ShelfRow>
    );
  if (state.status !== "loaded") return null;
  return (
    <>
      {state.data.slice(0, ROWS).map((tag) => (
        <LoadedShelf
          key={tag.id}
          head={{ title: tag.name, sub: t("worksN", { n: tag.count }), more: { label: t("all"), href: videoDomain.browseHref(mediaType, { tag: tag.id }) } }}
          mediaType={mediaType}
          shape={shape}
          load={() => browseByFacet({ mediaType, field: "tag", value: String(tag.id), limit: RAIL })}
          cardsOf={itemsOf}
        />
      ))}
    </>
  );
}
