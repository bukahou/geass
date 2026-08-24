/**
 * 各资源包装层共用的入参形状。
 *
 * /api-old 端点于 2026-08-24 整体删除后, 由它们生成的 SearchAnimeParams /
 * SearchDramaParams 等类型随之消失。这些形状本就跨资源一致, 集中定义一份即可。
 */

/** 关键词搜索入参 (旧 SearchXxxParams 随 /api-old 端点删除而消失, 形状本就是这三个字段) */
export interface KeywordSearchParams {
  keyword: string;
  page?: number;
  pageSize?: number;
}

