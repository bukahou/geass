"use client";

/**
 * 全部专辑 (/music/albums) —— 按发行日倒序, 滚到底自动加载; 可按「全部 / 专辑 / 单曲与 EP」筛。
 *
 * ⭐ 筛选写在网址上 (?group=albums|singles), 分组在服务端做、每组各自分页 —— ⛔ 不拆已经取到的那一页。
 * ⭐ 换筛选 = 换 key 整张网格重建, 游标与已加载的卡一并清空。
 */
import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { ChipRow, ScopeChip } from "@/components/desk";
import { useCrumbs } from "@/components/shell/chrome";
import { PosterGrid } from "@/components/video/PosterGrid";
import { MusicHero } from "./MusicHero";
import { albumsPage, type AlbumGroup } from "./musicData";
import s from "./Music.module.css";

export function AlbumList() {
  // ⚠️ 用了 useSearchParams, 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <AlbumListInner />
    </Suspense>
  );
}

const GROUPS: AlbumGroup[] = ["albums", "singles"];

function AlbumListInner() {
  const t = useTranslations("music");
  useCrumbs([{ label: t("home.title"), href: "/music" }, { label: t("tabs.albums") }]);
  const raw = useSearchParams().get("group");
  const group = GROUPS.includes(raw as AlbumGroup) ? (raw as AlbumGroup) : undefined;
  return (
    <>
      <MusicHero tab="albums" small sub={t("albums.sub")} />
      <div className={s.page}>
        <div className={s.filters}>
          <b>{t("albums.only")}</b>
          <ChipRow label={t("albums.only")}>
            <ScopeChip href="/music/albums" selected={!group} keepScroll>
              {t("albums.all")}
            </ScopeChip>
            {GROUPS.map((g) => (
              <ScopeChip key={g} href={`/music/albums?group=${g}`} selected={group === g} keepScroll>
                {t(`albums.group.${g}`)}
              </ScopeChip>
            ))}
          </ChipRow>
        </div>
        <PosterGrid key={group ?? "all"} skeletonType="album" loadPage={(cursor) => albumsPage(group, cursor)} />
      </div>
    </>
  );
}
