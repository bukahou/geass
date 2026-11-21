/**
 * 后台的端点门面 —— 类型与请求函数都由 orval 从 api/openapi/gateway.yaml 生成 (src/api/generated),
 * 这里只给页面一个稳定的入口 (默认参数、取出列表字段)。契约一改, 页面在编译期就报错, ⛔ 不手抄类型。
 */
import { adminCacheStatus, adminContentRanking, adminDashboard, adminTagHeat, adminUserActivity, adminWatchDepth, adminWatchTrend, purgeMediaCache } from "./generated/admin-console/admin-console";
import { login as authLogin } from "./generated/auth/auth";
import type {
  AdminCacheStatus,
  AdminDashboard,
  AdminMediaTypeStat,
  AdminRankedItem,
  AdminRankingInputOrder,
  AdminRecentItem,
  AdminTagHeatItem,
  AdminTrendPoint,
  AdminUserActivity,
  AdminWatchDepth,
  AuthResult,
} from "./generated/model";

export type MediaTypeStat = AdminMediaTypeStat;
export type RecentItem = AdminRecentItem;
export type Dashboard = AdminDashboard;
export type TrendPoint = AdminTrendPoint;
export type RankedItem = AdminRankedItem;
export type TagHeatItem = AdminTagHeatItem;
export type WatchDepth = AdminWatchDepth;
export type UserActivity = AdminUserActivity;
export type CacheStatus = AdminCacheStatus;
export type LoginResult = AuthResult;

export const fetchDashboard = () => adminDashboard({ recentLimit: 10 });

export const fetchWatchTrend = (days: number, mediaType?: string) =>
  adminWatchTrend({ days, ...(mediaType ? { mediaType } : {}) }).then((r) => r.points);

export const fetchRanking = (mediaType: string, order: AdminRankingInputOrder, limit = 20) =>
  adminContentRanking({ mediaType, order, limit }).then((r) => r.items);

export const fetchTagHeat = (mediaType: string) => adminTagHeat({ mediaType }).then((r) => r.tags);

export const fetchWatchDepth = (mediaType?: string) => adminWatchDepth(mediaType ? { mediaType } : {});

export const fetchUserActivity = () => adminUserActivity().then((r) => r.users);

export const fetchCacheStatus = () => adminCacheStatus();

export const purgeCache = (resource?: string) => purgeMediaCache(resource ? { resource } : {});

// 登录 (走公共 auth 端点)
export const login = (username: string, password: string) => authLogin({ username, password });
