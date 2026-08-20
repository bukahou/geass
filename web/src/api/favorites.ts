/**
 * ========================================
 * Favorites API (geass-go BFF)
 * ========================================
 * 需登录 (gateway 从 JWT 注入 x-user-id)。底层 orval 生成函数 (/api/favorite/*)。
 *
 * 6 端点: listFavorites / toggleFavorite / addFavorite / removeFavorite / checkFavorite / batchCheckFavorites。
 */

// MediaType 是前端概念 (含 threed/clip/album); 后端按 string 处理。
export type MediaType = "anime" | "av" | "ura_anime" | "threed" | "clip" | "album" | "drama" | "movie";

// 写操作仍是 POST (未变); 列表/查询从 GET 切到 POST (queryFavorites/checkFavoritePost),
// 用别名导出保持页面调用名不变 (listFavorites/checkFavorite)。
export {
  queryFavorites as listFavorites,
  checkFavoritePost as checkFavorite,
  toggleFavorite,
  addFavorite,
  removeFavorite,
  batchCheckFavorites,
} from "@/api/generated/favorite/favorite";

export type {
  FavoriteItem,
  FavoriteStatus,
  FavoritePage,
  MediaInfo,
  BatchCheckResult,
} from "@/api/generated/model";
