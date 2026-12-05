/**
 * 首页与分类页几块共用的清单 —— 各取一次 (sharedLoad), 几块一起用。
 * ⭐ 顺序都是后端给的: 季度新到旧、题材按作品数多到少; ⛔ 前端不排、不筛。
 */
import { getSpotlight, listAnimeSeasons, listMediaTags, listReleasedByType } from "@/api/v2/generated/browse/browse";
import type { MediaCard, MediaCardPage, MediaType, SeasonRef, TagCount } from "@/api/v2/generated/model";
import { sharedLoad } from "./sharedLoad";

/** 题材清单一次取够 (分类页「全部题材」要全部; 首页、各排只取前几个) */
const TAG_LIMIT = 50;

export const loadSeasons = (): Promise<SeasonRef[]> => sharedLoad("seasons", async () => (await listAnimeSeasons())?.items ?? []);

/** 有名字的题材 (取不到名字时后端给空串, 跳过) */
export const loadTags = (mediaType: MediaType): Promise<TagCount[]> =>
  sharedLoad(`tags:${mediaType}`, async () => ((await listMediaTags(mediaType, { limit: TAG_LIMIT }))?.items ?? []).filter((x) => x.name));

/**
 * 这一类今天的代表作 (分类页头部的底图)。取不到 (这一类没有合格的 = 404, 或别的失败) 都是 null:
 * 头部照样出, 只是没有图 —— 底图是装饰, ⛔ 不为它整个头部报错。
 */
export const loadSpotlight = (mediaType: MediaType): Promise<MediaCard | null> =>
  sharedLoad(`spotlight:${mediaType}`, () => getSpotlight(mediaType).then((c) => c ?? null, () => null));

/** 「最新上映」的第一页: 电影「推荐」的第一排与头部那句「最新上映的是《…》」共用 */
export const loadReleased = (mediaType: MediaType): Promise<MediaCardPage> =>
  sharedLoad(`released:${mediaType}`, () => listReleasedByType(mediaType, { limit: 14 }));
