/**
 * ========================================
 * Favorites API (geass-go BFF)
 * ========================================
 * 需登录 (gateway 从 JWT 注入 x-user-id)。底层 orval 生成函数 (/api/favorite/*)。
 *
 * 6 端点: listFavorites / toggleFavorite / addFavorite / removeFavorite / checkFavorite / batchCheckFavorites。
 */

// MediaType 是前端概念 (含 threed/clip/album); 后端按 string 处理。
export type MediaType = "anime" | "av" | "ura_anime" | "threed" | "clip" | "album" | "drama";

export {
  listFavorites,
  toggleFavorite,
  addFavorite,
  removeFavorite,
  checkFavorite,
  batchCheckFavorites,
} from "@/api/generated/favorite/favorite";

export type {
  FavoriteItem,
  FavoriteStatus,
  FavoritePage,
  MediaInfo,
  BatchCheckResult,
} from "@/api/generated/model";
