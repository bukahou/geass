"use client";

/**
 * 专辑页下面的相关专辑: 后端给几组画几组 (目前 同一歌手 / 同一分类), 顺序照后端, 每组一排可翻。
 * ⭐ 组名按 key 取本地化文案 (不认识的 key 用后端给的 label); 按歌手的那组段头带「歌手主页」—— 用 facet.value (主歌手本名)。
 * ⭐ 取失败只在这一排说、只重试这一排; 一组都没有就整段不出现。
 */
import { useTranslations } from "next-intl";
import { getAlbumRelated } from "@/api/v2/generated/browse/browse";
import type { RelatedGroup } from "@/api/v2/generated/model";
import { SectionFailure, SectionSkeleton, ShelfRow, useSection } from "@/components/desk";
import { AlbumRail } from "./AlbumShelf";

const KNOWN = ["sameArtist", "sameCategory"];

export function AlbumRelated({ albumId }: { albumId: number }) {
  const t = useTranslations("music.album.related");
  const { state, reload } = useSection(async () => (await getAlbumRelated(albumId))?.groups ?? []);
  if (state.status === "loading")
    return (
      <ShelfRow title={t("sameArtist")}>
        <SectionSkeleton mediaType="album" count={9} />
      </ShelfRow>
    );
  if (state.status === "failed")
    return (
      <ShelfRow title={t("sameArtist")} noArrows>
        <SectionFailure onRetry={reload} />
      </ShelfRow>
    );
  return (
    <>
      {state.data
        .filter((g) => g.items.length > 0)
        .map((g) => (
          <ShelfRow key={g.key} title={KNOWN.includes(g.key) ? t(g.key) : g.label} sub={g.value} more={moreOf(g, t("artistPage"))}>
            <AlbumRail items={g.items} label={g.label} />
          </ShelfRow>
        ))}
    </>
  );
}

/** 按歌手的那组: 去歌手主页 */
function moreOf(g: RelatedGroup, label: string) {
  return g.facet.field === "artist" ? { label, href: `/music/artist/${encodeURIComponent(g.facet.value)}` } : undefined;
}
