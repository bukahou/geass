/**
 * ========================================
 * Album API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/album)。重构 (P3): 专辑筛选/详情切到 POST 新端点 (/api/albums/query, /detail)。
 * 保持旧函数名/签名, 页面零改动。tracks/random 仍走原 GET (不在聚合重构范围)。
 */
import { queryAlbums, getAlbumDetailPost } from "@/api/generated/album/album";

// queryAlbums 直接导出: 新调用方请用它 (order 枚举完整含 release), listAlbums 是旧签名兼容壳。
export { queryAlbums };
import type { AlbumDetail, AlbumPage, ListAlbumsParams } from "@/api/generated/model";

export {
  randomAlbums,
  searchTracks,
  randomTracks,
  getTrackById,
} from "@/api/generated/album/album";

export type {
  Album,
  Track,
  AlbumDetail,
  TrackDetail,
  AlbumPage,
  TrackPage,
} from "@/api/generated/model";

// listAlbums: 旧 {category|order} → 新 /query。
export function listAlbums(params?: ListAlbumsParams): Promise<AlbumPage> {
  return queryAlbums({
    page: params?.page,
    pageSize: params?.pageSize,
    category: params?.category,
    order: params?.order as any,
  });
}

// searchAlbums: 旧 {keyword, by:title|artist} → 新 /query (后端搜 artist+title 两列, by 不再需要)。
export function searchAlbums(params: { keyword: string; by?: string; page?: number; pageSize?: number }): Promise<AlbumPage> {
  return queryAlbums({ keyword: params.keyword, page: params.page, pageSize: params.pageSize });
}

export function getAlbumById(id: number): Promise<AlbumDetail> {
  return getAlbumDetailPost({ id });
}
