"use client";

/**
 * 全部专辑 (/music/albums) —— 按发行日倒序, 滚到底自动加载。
 * ⭐ 用 /browse/album/released (2026-11-09 起): 意图写在地址上。/browse/album/recent 对专辑也是发行日
 *   (历史例外), 但那是给片库首页对齐用的, 页面上不再依赖它。
 * ⭐ 不给「最新入库」切换: 122 张专辑的入库时间只有 4 个取值, 按入库排没有意义。
 *   副文案把发行日放第一段 (只知到年 / 月的原样显示), 让顺序看得懂。
 *   iOS 那边是"按分类取并集"的权宜之计 (早于这个端点上线), ⛔ 不照抄。
 */
import { useTranslations } from "next-intl";
import { PageHeader } from "@/components/shell/PageHeader";
import { useSection } from "@/components/desk";
import { getLibraryOverview, listReleasedByType } from "@/api/v2/generated/browse/browse";
import { PosterGrid } from "@/components/video/PosterGrid";
import { releasedSubtitleParts } from "@/components/video/cardSubtitle";

export default function Page() {
  const t = useTranslations("music.albums");
  const tb = useTranslations("browse");
  // 总数取自片库总览 (与频道区「全部专辑 122」同一口径); 取不到就不显示
  const { state } = useSection(async () => (await getLibraryOverview())?.sections?.find((s) => s.mediaType === "album")?.count);
  const total = state.status === "loaded" ? state.data : undefined;
  return (
    <>
      <PageHeader
        title={t("title")}
        sub={
          <span>
            {total !== undefined && <span className="font-mono">{total} · </span>}
            {t("byRelease")}
          </span>
        }
      />
      <div className="mx-auto w-full max-w-[1600px] px-4 py-6 min-[900px]:px-8">
        <PosterGrid
          skeletonType="album"
          loadPage={(cursor) => listReleasedByType("album", { limit: 40, cursor })}
          subtitleFor={(c) => releasedSubtitleParts(c, tb)}
        />
      </div>
    </>
  );
}
