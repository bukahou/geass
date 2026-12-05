/**
 * 私密分类页 (/private?type=) 各类有哪些视图 —— 页签、缺省视图、带筛选参数进来时落到哪。
 *
 *   AV    推荐 · 最新发布 · 最新入库 · 主演 · 厂牌      ?type=av[&view=released|recent|actress|maker]
 *   里番  推荐 · 最新发布 · 最新入库 · 系列 · 制作      ?type=uraanime[&view=…|series|maker]
 *   3D    推荐 · 全部 · 工作室                          ?type=threed[&view=released|studio]
 *   短剧  (没有页签, 筛选 + 一整墙)                     ?type=clip
 *   音声  自己的一页 (没有封面, 按系列聚合)             ?type=voice
 *
 * ⭐ 缺省是「推荐」(view 不写)。网址里只带 &tag= / 维度筛选 (作品页的标签、旧链接) 时落到能筛的那个视图;
 *   旧的 &sort=added 落到「最新入库」。
 * ⭐ 视图的清单只在这里一份: 页签、头部、网址解析都从这里读; 每个视图画什么见 CategoryPage 的表, ⛔ 组件里不写 if (type === …)。
 */
import type { FacetField, MediaType } from "@/api/v2/generated/model";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";

/** 墙视图 (按什么顺序列一整墙) 与目录视图 (某个维度的全部取值) */
export type WallView = "released" | "recent" | "all";
export type PrivateView = "home" | WallView | Extract<FacetField, "actress" | "series" | "maker" | "studio">;

interface CategoryViews {
  /** 页签 (第一个是缺省视图); 空 = 没有页签, 只有 all 一个视图 */
  tabs: PrivateView[];
  /** 网址里只带筛选参数时落到的视图 */
  filterView: PrivateView;
}

const VIEWS: Partial<Record<MediaType, CategoryViews>> = {
  av: { tabs: ["home", "released", "recent", "actress", "maker"], filterView: "released" },
  uraanime: { tabs: ["home", "released", "recent", "series", "maker"], filterView: "released" },
  threed: { tabs: ["home", "released", "studio"], filterView: "released" },
  clip: { tabs: [], filterView: "all" },
};

export function categoryViews(type: MediaType): CategoryViews {
  return VIEWS[type] ?? { tabs: [], filterView: "all" };
}

/** 网址 → 当前视图 (手改的、过时的 view 值落回缺省) */
export function resolveView(type: MediaType, params: URLSearchParams): PrivateView {
  const { tabs, filterView } = categoryViews(type);
  if (tabs.length === 0) return "all";
  const raw = params.get("view") as PrivateView | null;
  if (raw && tabs.includes(raw)) return raw;
  if (params.get("sort") === "added" && tabs.includes("recent")) return "recent";
  const facet = sourceOf(privateDomain, type)?.facet;
  if (params.get("tag") || (facet && params.get(facet.field))) return filterView;
  return tabs[0];
}

/** 某个视图的地址 (换视图时筛选一并清掉) */
export function viewHref(type: MediaType, view: PrivateView): string {
  const q = new URLSearchParams({ type });
  if (view !== "home" && view !== "all") q.set("view", view);
  return `/private?${q}`;
}
