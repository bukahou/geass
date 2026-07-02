/**
 * ========================================
 * AV API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/av)。重构 (P3): 底层切到全 POST + body 新端点 (/api/av/query 等)。
 * 保持旧函数名/签名, 内部改调 queryAv/getAvDetailPost/viewAvPost —— 页面零改动。
 */
import {
  queryAv,
  getAvDetailPost,
  viewAvPost,
  queryAvUsedActresses,
} from "@/api/generated/av/av";
import type { AvDetail, AvPage, ListAvParams } from "@/api/generated/model";

export type { Av, AvDetail, AvPage } from "@/api/generated/model";

// listAv: 旧 {order|actress|year|tag} 分发 → 新 /query。
export function listAv(params?: ListAvParams): Promise<AvPage> {
  return queryAv({
    page: params?.page,
    pageSize: params?.pageSize,
    actress: params?.actress,
    year: params?.year,
    order: params?.order as any,
    tagIds: params?.tag ? params.tag.split(",").map((s) => Number(s.trim())).filter((n) => !Number.isNaN(n)) : undefined,
  });
}

export function searchAv(params: { keyword: string; page?: number; pageSize?: number }): Promise<AvPage> {
  return queryAv({ keyword: params.keyword, page: params.page, pageSize: params.pageSize });
}

export function getAvById(id: number): Promise<AvDetail> {
  return getAvDetailPost({ id });
}

export function incrementAvView(id: number) {
  return viewAvPost({ id });
}

/** 演员下拉列表 — 走网关 POST /api/av/actresses (去重)。 */
export async function getAvActresses(): Promise<string[]> {
  return (await queryAvUsedActresses()) ?? [];
}

// 可组合查询直通 (config 层组合筛选用)
export { queryAv } from "@/api/generated/av/av";
export type { AvQueryInput } from "@/api/generated/model";
