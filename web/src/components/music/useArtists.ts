"use client";

/**
 * 歌手目录 (首页拼盘与音乐首页共用一次取法)。
 *
 * ⭐ 一次取到契约上限 (200, 不分页)。返回的条数小于上限 = 拿到的就是全部, 此时 total 才是真的歌手数;
 *   等于上限时可能被截断, total 为 undefined (界面不显示数字), ⛔ 不把「已加载几条」当总数。
 */
import { listAlbumArtists } from "@/api/v2/generated/browse/browse";
import type { ArtistSummary } from "@/api/v2/generated/model";
import { useSection } from "@/components/desk";

const ARTIST_LIMIT = 200;

export function useArtists() {
  return useSection(async (): Promise<{ items: ArtistSummary[]; total?: number }> => {
    const items = (await listAlbumArtists({ limit: ARTIST_LIMIT }))?.items ?? [];
    return { items, total: items.length < ARTIST_LIMIT ? items.length : undefined };
  });
}
