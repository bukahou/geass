/**
 * 视频分类页 (/video?type=) 各类有哪些视图 —— 页签、缺省视图、只带题材进来时落到哪。
 *
 *   动画  推荐 · 按季度 · 按评分 · 按题材      ?type=anime[&view=season|rating|tags]
 *   电影  推荐 · 最新上映 · 最新入库 · 按评分   ?type=movie[&view=released|recent|rating]
 *   剧集  (没有页签, 一整墙)                    ?type=drama
 *
 * ⭐ 缺省是「推荐」(view 不写)。网址里只有 &tag= (作品页的标签点过来) 时落到能按题材筛的那个视图。
 * ⭐ 视图的清单只在这里一份: 页签、头部的说明、网址解析都从这里读。
 */
import type { MediaType } from "@/api/v2/generated/model";

export type ViewKey = "home" | "season" | "rating" | "tags" | "released" | "recent" | "all";

interface CategoryViews {
  /** 页签 (第一个是缺省视图); 空 = 没有页签, 只有 all 一个视图 */
  tabs: ViewKey[];
  /** 网址里只带了 tag 时落到的视图 */
  tagView: ViewKey;
}

const VIEWS: Partial<Record<MediaType, CategoryViews>> = {
  anime: { tabs: ["home", "season", "rating", "tags"], tagView: "tags" },
  movie: { tabs: ["home", "released", "recent", "rating"], tagView: "released" },
  drama: { tabs: [], tagView: "all" },
};

export function categoryViews(type: MediaType): CategoryViews {
  return VIEWS[type] ?? { tabs: [], tagView: "all" };
}

/** 网址 → 当前视图 (手改的、过时的 view 值落回缺省) */
export function resolveView(type: MediaType, params: URLSearchParams): ViewKey {
  const { tabs, tagView } = categoryViews(type);
  if (tabs.length === 0) return "all";
  const raw = params.get("view") as ViewKey | null;
  if (raw && tabs.includes(raw)) return raw;
  return params.get("tag") ? tagView : tabs[0];
}

/** 某个视图的地址 (换视图时题材、季度等筛选一并清掉) */
export function viewHref(type: MediaType, view: ViewKey): string {
  const q = new URLSearchParams({ type });
  if (view !== "home" && view !== "all") q.set("view", view);
  return `/video?${q}`;
}
