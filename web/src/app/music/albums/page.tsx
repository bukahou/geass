"use client";

/**
 * 全部专辑 (/music/albums) —— 按发行日倒序, 滚到底自动加载。
 * ⭐ 用 /browse/album/recent (与片库口径一致: album 的"最新"按发行日, 不按入库时间)。
 *   iOS 那边是"按分类取并集"的权宜之计 (早于这个端点上线), ⛔ 不照抄。
 */
import { useTranslations } from "next-intl";
import { PageHeader } from "@/components/shell/PageHeader";
import { useSection } from "@/components/desk";
import { getLibraryOverview, listRecentByType } from "@/api/v2/generated/browse/browse";
import { PosterGrid } from "@/components/video/PosterGrid";

export default function Page() {
  const t = useTranslations("music.albums");
  // 总数取自片库总览 (与频道区「全部专辑 122」同一口径); 取不到就不显示
  const { state } = useSection(async () => (await getLibraryOverview())?.sections?.find((s) => s.mediaType === "album")?.count);
  const total = state.status === "loaded" ? state.data : undefined;
  return (
    <>
      <PageHeader title={t("title")} sub={total !== undefined ? <span className="font-mono">{total}</span> : undefined} />
      <div className="mx-auto w-full max-w-[1600px] px-4 py-6 min-[900px]:px-8">
        <PosterGrid skeletonType="album" loadPage={(cursor) => listRecentByType("album", { limit: 40, cursor })} />
      </div>
    </>
  );
}
