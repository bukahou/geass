/**
 * 音乐各页的取数 —— 页面只从这里取, 端点与参数集中在一处 (以后改到服务端取也只动这里)。
 *
 * ⭐ 歌手目录与页头底图按会话缓存在模块里: 三个页签、首页拼块、专辑页的署名头像都用同一份, 切页不重取。
 *   失败不缓存 (下次用到再试)。音乐库是静态的, 一次会话里不会变。
 */
import { browseByFacet, listAlbumArtists, listRecentByType, listSongs } from "@/api/v2/generated/browse/browse";
import type { ArtistSummary, MediaCard, MediaCardPage } from "@/api/v2/generated/model";

/** 歌手目录一次取到契约上限 (不分页) */
const ARTIST_LIMIT = 200;

export interface ArtistDirectory {
  items: ArtistSummary[];
  /** 拿到的就是全部时才有 (条数小于上限); 等于上限可能被截断, ⛔ 不把「已加载几条」当总数 */
  total?: number;
}

let artists: Promise<ArtistDirectory> | null = null;

export function loadArtists(): Promise<ArtistDirectory> {
  if (!artists) {
    artists = listAlbumArtists({ limit: ARTIST_LIMIT }).then(
      (r) => {
        const items = r?.items ?? [];
        return { items, total: items.length < ARTIST_LIMIT ? items.length : undefined };
      },
      (e) => {
        artists = null;
        throw e;
      },
    );
  }
  return artists;
}

/**
 * 目录里的这位歌手 (按主歌手本名精确匹配, 与 by-facet 同一口径); 不在目录里为 undefined。
 * complete = 目录是全的 (没被上限截断): 只有这时「不在目录里」才能说明没有这位歌手。
 */
export async function findArtist(name: string): Promise<{ artist?: ArtistSummary; complete: boolean }> {
  const dir = await loadArtists();
  return { artist: dir.items.find((a) => a.name === name), complete: dir.total !== undefined };
}

let feature: Promise<MediaCard | null> | null = null;

/** 音乐页头的底图: 最新一张带封面的专辑 (与「最新专辑」那一排的第一张一致) */
export function loadMusicFeature(): Promise<MediaCard | null> {
  if (!feature) {
    feature = listRecentByType("album", { limit: 6 }).then(
      (r) => r?.items.find((c) => c.coverUrl) ?? null,
      () => {
        feature = null;
        return null;
      },
    );
  }
  return feature;
}

export type AlbumGroup = "albums" | "singles";

/** 全部专辑 (按发行日倒序; 分组在服务端做, 每组各自分页) */
export const albumsPage = (group: AlbumGroup | undefined, cursor?: string): Promise<MediaCardPage> =>
  listRecentByType("album", { limit: 40, cursor, ...(group ? { albumGroup: group } : {}) });

export const recentAlbums = async (limit: number): Promise<MediaCard[]> => (await listRecentByType("album", { limit }))?.items ?? [];

/** 某位歌手 (主歌手) 的专辑; group 缺省 = 不分组 */
export const artistAlbumsPage = (name: string, group: AlbumGroup | undefined, limit: number, cursor?: string): Promise<MediaCardPage> =>
  browseByFacet({ mediaType: "album", field: "artist", value: name, limit, cursor, ...(group ? { albumGroup: group } : {}) });

/** 歌曲 (按歌去重); artist 缺省 = 全部 */
export const songsPage = (artist: string | undefined, limit: number, cursor?: string): Promise<MediaCardPage> =>
  listSongs({ limit, cursor, ...(artist ? { artist } : {}) });
