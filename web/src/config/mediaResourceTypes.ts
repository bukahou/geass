/**
 * ========================================
 * 媒体资源配置契约 (≈ iOS MediaResource 协议)
 * ========================================
 * 6 个视频资源页的共性逻辑由通用组件 MediaListPage 承担 (80%),
 * 本契约只声明各资源的差异点 (20%): 取数 / 详情映射 / 筛选维度 / 卡片布局。
 * 新增资源 = 在 mediaResources.ts 加一个配置对象, 不再复制页面。
 */
import type { BaseMediaInfo, Tag } from "@/types/media";
import type { MediaItemBase } from "@/utils/mediaAdapter";

/** 列表查询状态 (统一对象; 可组合资源全维度 AND, 独立端点资源在 fetchPage 内部裁决互斥) */
export interface MediaListQuery {
  /** 排序: release / view / favorite */
  sort: string;
  /** 名字检索关键词 (空串 = 不检索) */
  keyword: string;
  /** 题材标签 (单选; null = 全部) */
  tagId: number | null;
  /** 资源特有维度值 (key = MediaExtraFilter.key; 如 year / actress / country / actor) */
  extra: Record<string, string | null>;
}

/** 详情解析结果: 弹窗渲染 + 播放所需的全部数据 (URL 全部来自后端, 前端纯消费) */
export interface MediaDetailResolved {
  item: MediaItemBase;
  /** 集号 → 完整播放 URL (单视频 = Map{1→url}) */
  episodeUrls: Map<number, string>;
}

/** 资源特有筛选维度 (标签之外的一行胶囊: 年份 / 演员 / 地区 / 系列) */
export interface MediaExtraFilter {
  key: string;
  labelZh: string;
  labelJa: string;
  /** 加载可选项 (used-X 端点, 去重后端聚合) */
  loadOptions: () => Promise<string[]>;
}

export interface MediaSortOption {
  key: string; // release / view / favorite
  labelZh: string;
  labelJa: string;
}

/** 一个视频资源的完整差异点配置 */
export interface MediaResourceConfig {
  /** 资源标识 (= 后端 mediaType: anime / drama / av / ura_anime / threed / clip) */
  key: string;
  /** 页面标题 */
  titleZh: string;
  titleJa: string;
  /**
   * 访问所需权限。null = 公开资源。
   *
   * ⚠️ 2026-09-05 从 minRole 数字换成权限字符串。旧模型是【档位阶梯】
   * (role>=2), 所以管理员顺带满足成人门槛; 新模型权限互相独立 ——
   * 只有 user:manage 的管理员【不再自动】能看成人内容。这是收紧。
   *
   * ⚠️ 这里的判断只用于【渲染与跳转】, ⛔ 不是门禁 —— 真正的门禁在网关。
   */
  requiredPermission: string | null;
  /** 卡片布局: poster 竖版 3:4 / landscape 横版 16:9 (3D/短剧) / wide 横版 3:2 (av, DMM 封套 800×538) */
  cardLayout: "poster" | "landscape" | "wide";
  /** Hero 轮播图 (public/banners/ 下, 与 iOS 同一套素材) */
  bannerImages: string[];

  sortOptions: MediaSortOption[];
  /** 资源特有维度 (0-2 个; 标签行始终存在) */
  extraFilters: MediaExtraFilter[];

  /** 取一页列表 (返回统一卡片模型; hasMore = 返回数 == pageSize) */
  fetchPage: (query: MediaListQuery, page: number, pageSize: number) => Promise<BaseMediaInfo[]>;
  /** 取在用标签 (去重, 喂标签胶囊行) */
  fetchUsedTags: () => Promise<Tag[]>;
  /** 取详情并映射为渲染/播放模型 (tagNames 由页面用已加载标签解析) */
  fetchDetail: (id: number, tagNames: (ids: number[]) => string[]) => Promise<MediaDetailResolved>;
  /** 观看数 +1 (fire-and-forget) */
  incrementView: (id: number) => Promise<unknown>;
}
