"use client";

/**
 * 全部专辑 (/music/albums) —— 按发行日倒序, 滚到底自动加载。
 * ⭐ 用 /browse/album/released: 意图写在地址上。
 * ⭐ 不给「最新入库」切换: 122 张专辑的入库时间只有 4 个取值, 按入库排没有意义。
 *   副文案把发行日放第一段 (只知到年 / 月的原样显示), 让顺序看得懂。
 */
import { useTranslations } from "next-intl";
import { listReleasedByType } from "@/api/v2/generated/browse/browse";
import { PageHeader, Wrap } from "@/components/shell/PageHeader";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { PosterGrid } from "@/components/video/PosterGrid";
import { releasedSubtitleParts } from "@/components/video/cardSubtitle";

export default function Page() {
  const t = useTranslations("music.albums");
  const tb = useTranslations("browse");
  const tm = useTranslations("music.home");
  const counts = useLibraryCounts();
  return (
    <Wrap>
      <PageHeader back={{ href: "/music", label: tm("title") }} title={t("title")} count={counts?.get("album")} sub={t("byRelease")} />
      <PosterGrid skeletonType="album" loadPage={(cursor) => listReleasedByType("album", { limit: 40, cursor })} subtitleFor={(c) => releasedSubtitleParts(c, tb)} />
    </Wrap>
  );
}
