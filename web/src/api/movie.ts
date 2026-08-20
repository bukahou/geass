/**
 * ========================================
 * Movie (电影) API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/movie), 底层调 orval 生成函数 (src/api/generated/movie)。
 *
 * 端点 (全 POST + JSON body, 每端点一职责):
 *   rankMovie (兼默认列表) / listMovieByTags / listMovieByDirector /
 *   listMovieByActor / listMovieByCountry / listMovieByYear / searchMovie /
 *   listMovieUsedTags|Directors|Actors|Countries|Years /
 *   getMovieDetail / incrementMovieView。
 *
 * 资源特性:
 *   - 恒单集 (detail.episodes 恒 1 条, 后端拼好的扁平 URL; 与其他资源同形状)
 *   - 元数据完整 (TMDb 补全: 导演/编剧/主演/片长/评分/原名/标语/剧照)
 *   - 排序多一档 rating (评分最高)
 *   - director / actors / country 均为逗号分隔多值: 从 used-* 选确切值 → by-* 精确筛
 * 公开内容: 无需登录 (网关 public 前缀)。
 */
export {
  rankMovie,
  listMovieByTags,
  listMovieByDirector,
  listMovieByActor,
  listMovieByCountry,
  listMovieByYear,
  searchMovie,
  getMovieDetail,
  incrementMovieView,
} from "@/api/generated/movie/movie";

export type { Movie, MovieDetail, MovieEpisode, MoviePage } from "@/api/generated/model";

import {
  listMovieUsedDirectors,
  listMovieUsedActors,
  listMovieUsedCountries,
  listMovieUsedYears,
} from "@/api/generated/movie/movie";
/** 电影在用类型标签见 @/api/tag 的 getMovieUsedTags (与其他资源共用 toLegacyTag 转换)。 */

/** 以下四个筛选维度: 后端已 split 逗号 + 去重 + 排序, 前端纯消费 */
export async function getMovieUsedDirectors(): Promise<string[]> {
  return (await listMovieUsedDirectors()) ?? [];
}

export async function getMovieUsedActors(): Promise<string[]> {
  return (await listMovieUsedActors()) ?? [];
}

export async function getMovieUsedCountries(): Promise<string[]> {
  return (await listMovieUsedCountries()) ?? [];
}

export async function getMovieUsedYears(): Promise<string[]> {
  return (await listMovieUsedYears()) ?? [];
}
