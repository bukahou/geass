/**
 * 统一搜索结果 → BaseMediaInfo 卡片数据适配。
 * 六类资源字段差异 (titleCn/titleJp/title/code) 在这里收敛, 覆盖层只消费统一形状。
 */
import type { Anime } from "@/api/anime";
import type { Drama } from "@/api/drama";
import type { Av } from "@/api/av";
import type { UraAnime } from "@/api/ura-anime";
import type { Threed } from "@/api/threed";
import type { Clip } from "@/api/clip";
import type { UnifiedSearchResponse } from "@/api/search";
import type { BaseMediaInfo } from "@/types/media";
import { buildCoverUrl } from "@/utils/media-url";
import { episodeBadge, multiEpisodeBadge, runtimeBadge } from "@/utils/mediaBadge";

function animeToBaseMedia(a: Anime): BaseMediaInfo {
  return {
    id: a.id,
    cnName: a.titleCn || a.titleJp || "",
    jpName: a.titleJp || a.titleCn || "",
    imageURL: buildCoverUrl(a.coverUrl, "anime"),
    viewCount: a.viewCount || 0,
    favoriteCount: a.favoriteCount || 0,
    rating: a.rating || undefined,
    badge: episodeBadge(a.totalEpisodes, a.isCompleted, "话"),
  };
}

function dramaToBaseMedia(d: Drama): BaseMediaInfo {
  return {
    id: d.id,
    cnName: d.titleCn || "",
    jpName: d.titleCn || "",
    imageURL: buildCoverUrl(d.coverUrl, "drama"),
    viewCount: d.viewCount || 0,
    favoriteCount: d.favoriteCount || 0,
    badge: episodeBadge(d.totalEpisodes, d.isCompleted, "集"),
  };
}

function avToBaseMedia(av: Av): BaseMediaInfo {
  return {
    id: av.id,
    cnName: av.title || av.code || "",
    jpName: av.code || av.title || "",
    imageURL: buildCoverUrl(av.coverUrl, "av"),
    viewCount: av.viewCount || 0,
    favoriteCount: av.favoriteCount || 0,
    badge: runtimeBadge(av.duration),
  };
}

function uraAnimeToBaseMedia(u: UraAnime): BaseMediaInfo {
  return {
    id: u.id,
    cnName: u.titleJp || "", // 生成类型仅 titleJp
    jpName: u.titleJp || "",
    imageURL: buildCoverUrl(u.coverUrl, "ura_anime"),
    viewCount: u.viewCount || 0,
    favoriteCount: u.favoriteCount || 0,
    badge: multiEpisodeBadge(u.episodes ?? 0, "话"), // 里番几乎全单话, 仅多话才出角标
  };
}

function threedToBaseMedia(t: Threed): BaseMediaInfo {
  return {
    id: t.id,
    cnName: t.title || "",
    jpName: t.title || "",
    imageURL: t.coverUrl || "",
    viewCount: t.viewCount || 0,
    favoriteCount: t.favoriteCount || 0,
    badge: multiEpisodeBadge(t.totalEpisodes, "话"),
  };
}

function clipToBaseMedia(c: Clip): BaseMediaInfo {
  return {
    id: c.id,
    cnName: c.title || "",
    jpName: c.title || "",
    imageURL: c.coverUrl || "",
    viewCount: c.viewCount || 0,
    favoriteCount: c.favoriteCount || 0,
    badge: multiEpisodeBadge(c.totalEpisodes, "集"),
  };
}

/** 资源 key → mediaResources 配置 key (uraAnime 命名差异在此吸收) */
export type SearchSectionKey = "anime" | "drama" | "av" | "uraAnime" | "threed" | "clip";

export interface SearchSection {
  type: SearchSectionKey;
  items: BaseMediaInfo[];
}

/** 把统一搜索响应按类型切成卡片分组 (空组剔除; 成人组由调用方按权限过滤) */
export function toSearchSections(res: UnifiedSearchResponse): SearchSection[] {
  const sections: SearchSection[] = [
    { type: "anime", items: res.results.anime.map(animeToBaseMedia) },
    { type: "drama", items: res.results.drama.map(dramaToBaseMedia) },
    { type: "av", items: res.results.av.map(avToBaseMedia) },
    { type: "uraAnime", items: res.results.uraAnime.map(uraAnimeToBaseMedia) },
    { type: "threed", items: res.results.threed.map(threedToBaseMedia) },
    { type: "clip", items: res.results.clip.map(clipToBaseMedia) },
  ];
  return sections.filter((s) => s.items.length > 0);
}

/** 成人内容分组 (role>=2 才展示) */
export const ADULT_SECTIONS: ReadonlySet<SearchSectionKey> = new Set(["av", "uraAnime", "threed", "clip"]);
