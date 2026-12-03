"use client";

/**
 * 歌手目录 (首页拼块、音乐页那一排歌手、专辑页的署名头像共用同一份, 见 musicData)。
 */
import { useSection } from "@/components/desk";
import { loadArtists } from "./musicData";

export function useArtists() {
  return useSection(loadArtists);
}
