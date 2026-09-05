/**
 * admin console 的端点封装 —— 类型对齐 api/openapi/gateway.yaml 的 Admin* schema。
 * 后台是唯一消费者, 手写类型即可, 不引 orval 生成链 (web/ 那套是给几十个端点准备的)。
 */
import { http } from "./client";

export interface MediaTypeStat {
  mediaType: string; totalItems: number; viewCountSum: number; favoriteCountSum: number;
}
export interface RecentItem { mediaType: string; id: number; title: string; createdAt?: string }
export interface Dashboard {
  mediaStats: MediaTypeStat[]; userTotal: number; favoriteTotal: number;
  historyTotal: number; recentItems: RecentItem[];
}
export const fetchDashboard = () =>
  http.post<Dashboard>("/api/admin/dashboard", { recentLimit: 10 }).then(r => r.data);

export interface TrendPoint { date: string; playCount: number; activeUsers: number }
export const fetchWatchTrend = (days: number, mediaType?: string) =>
  http.post<{ points: TrendPoint[] }>("/api/admin/watch-trend",
    { days, ...(mediaType ? { mediaType } : {}) }).then(r => r.data.points);

export interface RankedItem {
  id: number; title: string; coverUrl?: string;
  viewCount: number; favoriteCount: number; conversion: number;
}
export const fetchRanking = (mediaType: string, order: "view" | "favorite" | "conversion", limit = 20) =>
  http.post<{ items: RankedItem[] }>("/api/admin/content/ranking",
    { mediaType, order, limit }).then(r => r.data.items);

export interface TagHeatItem {
  tagId: number; tagName: string; itemCount: number;
  watchedItemCount: number; playCount: number;
}
export const fetchTagHeat = (mediaType: string) =>
  http.post<{ tags: TagHeatItem[] }>("/api/admin/content/tag-heat", { mediaType }).then(r => r.data.tags);

export interface CoverageStat { mediaType: string; totalItems: number; watchedItems: number }
export interface CompletionStat { completed: number; aboveHalf: number; belowHalf: number }
export interface EpisodeDropPoint { episode: number; playCount: number }
export interface WatchDepth {
  coverage: CoverageStat[]; completion: CompletionStat; episodeDrop: EpisodeDropPoint[];
}
export const fetchWatchDepth = (mediaType?: string) =>
  http.post<WatchDepth>("/api/admin/content/watch-depth",
    mediaType ? { mediaType } : {}).then(r => r.data);

export interface UserActivity {
  /** UUID 字符串形式 */
  userId: string;
  username: string;
  /** ⭐ 空数组是正常状态(普通用户), ⛔ 不是"未加载" */
  permissions: string[];
  status: string;
  lastLoginAt?: string; loginCount: number;
  historyCount: number; favoriteCount: number; lastPlayedAt?: string;
}
export const fetchUserActivity = () =>
  http.post<{ users: UserActivity[] }>("/api/admin/user-activity", {}).then(r => r.data.users);

export interface CacheStatus {
  available: boolean; mediaKeyCount: number; keyspaceHits: number; keyspaceMisses: number;
}
export const fetchCacheStatus = () =>
  http.post<CacheStatus>("/api/admin/cache/status", {}).then(r => r.data);
export const purgeCache = (resource?: string) =>
  http.post<{ deletedKeys: number }>("/api/admin/cache/purge",
    resource ? { resource } : {}).then(r => r.data);

// 登录 (走公共 auth 端点)
export interface LoginResult {
  accessToken: string;
  user: { id: string; username: string; permissions: string[] };
}
export const login = (username: string, password: string) =>
  http.post<LoginResult>("/api/auth/login", { username, password }).then(r => r.data);
