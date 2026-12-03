"use client";

/**
 * 音乐三个页签 (推荐 / 全部专辑 / 全部歌曲) 共用的页头: 特大的「音乐」+ 专辑数 + 一句说明 + 页签。
 * ⭐ 底图是最新一张带封面的专辑 (只有方封面 ⇒ PageHero 画「氛围色 + 右半边放大的封面」)。
 * ⭐ 推荐页是大的 (右下「画面来自」), 另两页是矮的。数量取不到就不显示。
 */
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { useSection } from "@/components/desk";
import { PageHero, type HeroTab } from "@/components/shell/PageHero";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { loadMusicFeature } from "./musicData";

export type MusicTab = "home" | "albums" | "songs";

export function MusicHero({ tab, sub, small }: { tab: MusicTab; sub?: ReactNode; small?: boolean }) {
  const t = useTranslations("music.tabs");
  const th = useTranslations("music.home");
  const counts = useLibraryCounts();
  const { state } = useSection(loadMusicFeature);
  const albums = counts?.get("album");
  const tabs: HeroTab[] = [
    { key: "home", label: t("home"), href: "/music" },
    { key: "albums", label: t("albums"), href: "/music/albums" },
    { key: "songs", label: t("songs"), href: "/music/songs" },
  ];
  return (
    <PageHero
      title={th("title")}
      count={albums !== undefined ? th("albumN", { n: albums }) : undefined}
      sub={sub}
      feature={state.status === "loaded" ? state.data : null}
      tabs={tabs}
      tab={tab}
      small={small}
    />
  );
}
