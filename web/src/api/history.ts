/**
 * ========================================
 * History API (geass-go BFF)
 * ========================================
 * 需登录。底层 orval 生成函数 (/api/history/*)。
 *
 * 5 端点: listHistory(别名 getHistoryList) / recordPlay / updateProgress /
 *        getProgress / getAnimeEpisodeProgress。
 * delete/clear 后端暂无对应 RPC → stub (需要时给 history 服务加 RPC)。
 */
export type { MediaType } from "./favorites";

// 读操作从 GET 切到 POST (queryHistory/getProgressPost/getAnimeEpisodeProgressPost);
// recordPlay/updateProgress 本就是 POST。别名导出保持页面调用名不变。
export {
  queryHistory as listHistory,
  queryHistory as getHistoryList,
  recordPlay,
  updateProgress,
  getProgressPost as getProgress,
  getAnimeEpisodeProgressPost as getAnimeEpisodeProgress,
} from "@/api/generated/history/history";

export type { HistoryItem, HistoryPage, ProgressResult } from "@/api/generated/model";

// 兼容旧名 History = HistoryItem
import type { HistoryItem } from "@/api/generated/model";
export type History = HistoryItem;

// delete/clear: 后端无 RPC, stub (degraded; 需要时补 history 服务 RPC + BFF 端点)
export async function deleteHistory(_params: { mediaType: string; mediaId: number }): Promise<void> {}
export async function clearHistory(): Promise<void> {}
