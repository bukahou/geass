/**
 * 内容领域的【取数配置】—— 视频与私密两个领域共用同一套首页 / 浏览页组件, 差别全在这里。
 *
 * ⭐ 为什么是配置而不是两份页面: 两个领域的页面结构完全相同 (首页按类型分段 → 查看全部 → 单类网格 + 标签),
 *   不同的只是"有哪些类型"和"每类怎么取数"。私密是第二个用到这套结构的领域, 复制一份就是两份必然漂移的代码。
 * ⭐ 每类的取数方式是一条【固定的】端点调用 (与网关的静态路由表同一个思路), ⛔ 组件里没有 if (type === ...)。
 *   音声的特殊之处 (走 /browse/voice、多一组 音声/喊麦 子筛选) 也只在它自己那一条配置里。
 */
import type { MediaCardPage, MediaType, RelatedResponse, TagCount } from "@/api/v2/generated/model";

/** 子筛选 (目前只有音声的 音声 / 喊麦): 与标签同一排、互斥单选 */
export interface SubFilter {
  /** 发给后端的字面量 (⛔ 前端不造值、不映射) */
  value: string;
  /** 翻译键 (browse.sub.*) */
  labelKey: string;
}

/**
 * 额外筛选维度 (目前只有 av 的「主演」): 浏览页在「最新入库」上方给一块按钮, 点一个进完整网格。
 * ⭐ 只在需要它的那一类配置里出现 —— 组件里没有 if (type === "av")。
 */
export interface FacetFilter {
  /** 网址参数名, 也是翻译键 (browse.facet.*) */
  key: "actress";
  /** 候选值 + 作品数 (后端已排好序, ⛔ 前端不排、不拆、不算) */
  options: () => Promise<{ value: string; count: number }[]>;
  /** 按某个值筛选 */
  byValue: (p: { value: string; limit: number; cursor?: string }) => Promise<MediaCardPage>;
}

export interface TypeSource {
  mediaType: MediaType;
  /** 最新 —— 首页那一段, 以及浏览页不带标签时的网格 */
  latest: (p: { limit: number; cursor?: string; sub?: string }) => Promise<MediaCardPage>;
  /** 标签清单 (带子筛选时只统计那一档作品身上的标签) */
  tags: (p: { limit: number; sub?: string }) => Promise<TagCount[]>;
  /**
   * 最新发布 —— 按发布日倒序的全量 (/browse/{type}/released, 发布日未知的排在最后)。
   * ⭐ 只在数据撑得起的类型上配置; 没有它, 「全部作品」网格就不出现「最新入库 / 最新发布」切换
   *   (组件里不写 if (type === …), 用户 2026-11-09 裁定 D6)。短剧暂不配 (日期多为空, D4b), 音声没有发布日 (D4a)。
   */
  released?: (p: { limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 按标签筛选 */
  byTag: (p: { tagId: number; limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 相关推荐 —— 每类是不同的端点 (契约: 每类推荐维度不同, ⛔ 不做 {mediaType} 分发) */
  related: (id: number) => Promise<RelatedResponse>;
  subFilters?: SubFilter[];
  facet?: FacetFilter;
  /** 首页分区的展示形态: 缺省 = 两行海报网格; "rows" = 行列表 (音声没有封面, 网格只会是一片灰块) */
  homeAs?: "rows";
}

export interface BrowseOpts {
  tag?: number | null;
  sub?: string | null;
  all?: boolean;
  /** 「全部作品」的顺序: "released" = 最新发布; 缺省 = 最新入库。只在 all 时生效 */
  sort?: "released" | null;
  /** 额外维度的取值: 网址里是 ?{key}={value} */
  facet?: { key: string; value: string } | null;
}

export interface Domain {
  key: "video" | "private";
  types: TypeSource[];
  /** 领域首页 */
  homeHref: string;
  /**
   * 单类浏览页的地址 (筛选状态在网址里: 可分享、可收藏、后退回到上一个筛选)。
   * 不带 tag / all / facet = 这一类的标签货架; tag = 该标签的完整网格; facet = 该维度取值 (如某位主演) 的完整网格;
   * all = 这一类全部作品的完整网格。三者互斥。all 时可再带 sort=released (最新发布)。
   */
  browseHref: (type: MediaType, opts?: BrowseOpts) => string;
}

export function sourceOf(domain: Domain, type: string | null): TypeSource | undefined {
  return domain.types.find((t) => t.mediaType === type);
}
