/**
 * 内容领域的【取数配置】—— 视频与私密两个领域共用同一套卡片墙 / 维度页 / 作品页组件, 差别全在这里。
 *
 * ⭐ 为什么是配置而不是两份页面: 两个领域的单类浏览完全相同 (筛选 + 卡片墙 + 维度页),
 *   不同的只是"有哪些类型"、"每类怎么取数"和"卡长什么样"。私密是第二个用到这套结构的领域, 复制一份就是两份必然漂移的代码。
 *   (视频分类页另有「推荐」等视图, 见 video/category; 它的墙仍是这里的 TypeWall。)
 * ⭐ 每类的取数方式是一条【固定的】端点调用 (与网关的静态路由表同一个思路), ⛔ 组件里没有 if (type === ...)。
 *   音声的特殊之处 (走 /browse/voice、多一组 有声剧 / 喊麦 子筛选、行列表) 也只在它自己那一条配置里。
 */
import type { FacetField, MediaCardPage, MediaType, RelatedResponse, TagCount } from "@/api/v2/generated/model";

/** 子筛选 (目前只有音声的 有声剧 / 喊麦): 音声页「只看」那一排、互斥单选 */
export interface SubFilter {
  /** 发给后端的字面量 (⛔ 前端不造值、不映射) */
  value: string;
  /** 翻译键 (browse.sub.*) */
  labelKey: string;
}

/**
 * 额外筛选维度 (私密各类: AV 主演 / 里番制作 / 3D 工作室 / 短剧出演): 卡片墙上方一排胶囊, 点一个就地筛选。
 * ⭐ 只在需要它的那一类配置里出现 —— 组件里没有 if (type === "av")。
 */
export interface FacetFilter {
  /** 维度 (by-facet 的 field), 也是网址参数名; 名字按类型取 (见 facetName.ts) */
  field: FacetField;
  /** 候选值 + 作品数 (后端已排好序, ⛔ 前端不排、不拆、不算) */
  options: () => Promise<{ value: string; count: number }[]>;
  /** 按某个值筛选 */
  byValue: (p: { value: string; limit: number; cursor?: string }) => Promise<MediaCardPage>;
}

/**
 * 这一类在片架 / 网格里用哪种卡 (纯展示, 按封面形状定):
 *   poster     竖版 / 方形封面, 字在封面下面 (MediaCardTile)
 *   landscape  16:9 横版卡, 有横版剧照就铺满, 没有就竖版封面立在左边 (LandscapeCard) —— 电影、剧集
 *   jacket     竖版海报卡: 封套是「背面 + 书脊 + 正面」连成的横图, 卡片只露右边的正面, 字在下面 (private/cards/JacketCard) —— AV、里番
 *   wide       横版卡: 封面本来就是 16:9 / 4:3, 字压在图的左下 (private/cards/WideCard) —— 3D、短剧
 */
export type CardShape = "poster" | "landscape" | "jacket" | "wide";

export interface TypeSource {
  mediaType: MediaType;
  /** 卡的样子; 缺省 poster */
  card?: CardShape;
  /** 最新 —— 片架那一排, 以及浏览页不带筛选时的网格 */
  latest: (p: { limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 标签清单 */
  tags: (p: { limit: number }) => Promise<TagCount[]>;
  /**
   * 最新发布 —— 按发布日倒序的全量 (/browse/{type}/released, 发布日未知的排在最后)。
   * ⭐ 只在数据撑得起的类型上配置; 没有它, 「全部作品」网格就不出现「最新入库 / 最新发布」切换
   *   (组件里不写 if (type === …), 用户 2026-11-09 裁定 D6)。短剧暂不配 (日期多为空, D4b), 音声没有发布日 (D4a)。
   */
  released?: (p: { limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 按评分从高到低 (/browse/{type}/rated) —— 只在后端支持的类型上配置 */
  rated?: (p: { limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 按标签筛选 */
  byTag: (p: { tagId: number; limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 相关推荐 —— 每类是不同的端点 (契约: 每类推荐维度不同, ⛔ 不做 {mediaType} 分发) */
  related: (id: number) => Promise<RelatedResponse>;
  subFilters?: SubFilter[];
  facet?: FacetFilter;
  /** 展示形态: 缺省 = 卡片; "rows" = 行列表 (音声没有封面, 网格只会是一片灰块) */
  homeAs?: "rows";
  /** 卡片与作品页的大字写主演名 (片名常有 60 字以上; 没有主演资料时仍写片名) —— AV */
  castHeadline?: boolean;
}

export interface BrowseOpts {
  /** 直接打开某个题材的网格 (作品页 / 音声页的标签) */
  tag?: number | null;
}

export interface Domain {
  key: "video" | "private";
  types: TypeSource[];
  /** 领域首页 */
  homeHref: string;
  /**
   * 单类浏览页的地址 (筛选状态在网址里: 可分享、可收藏、后退回到上一个筛选)。
   * 不带 tag = 这一类的全部作品网格; tag = 该题材的网格。页内的其余筛选 (视图 / 排序 / 主演 / 只看) 由浏览页自己拼。
   */
  browseHref: (type: MediaType, opts?: BrowseOpts) => string;
}

export function sourceOf(domain: Domain, type: string | null): TypeSource | undefined {
  return domain.types.find((t) => t.mediaType === type);
}
