"use client";

/**
 * 横幅海报墙用的封面 —— 本领域最近入库作品的封面。
 *
 * ⭐ 各领域取不同的类型: 视频 = 动漫 + 电影 + 剧集 / 音乐 = 专辑 / 私密 = AV + 里番。
 * ⭐ 模块级缓存: 横幅在每个页面都出现, ⛔ 不能每次切页都重取一遍。
 * ⚠️ 取不到 (网络失败) 时返回空数组, 横幅只剩渐变底 —— 它是装饰, 失败不该报错。
 */
import { useEffect, useState } from "react";
import { listRecentByType } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";

export type BannerDomain = "video" | "music" | "private";

const SOURCES: Record<BannerDomain, MediaType[]> = {
  video: ["anime", "movie", "drama"],
  music: ["album"],
  private: ["av", "uraanime"],
};

const cache = new Map<BannerDomain, Promise<string[]>>();

function load(domain: BannerDomain): Promise<string[]> {
  let p = cache.get(domain);
  if (!p) {
    p = Promise.all(SOURCES[domain].map((t) => listRecentByType(t, { limit: 24 }).catch(() => null)))
      .then((pages) => {
        // 有一类取失败就不缓存这次结果: 否则一次网络抖动后横幅直到刷新页面都缺这一类
        if (pages.some((pg) => pg === null)) cache.delete(domain);
        return pages.flatMap((pg) => (pg?.items ?? []).map((c) => c.coverUrl).filter((u): u is string => !!u));
      })
      .catch(() => {
        cache.delete(domain);
        return [];
      });
    cache.set(domain, p);
  }
  return p;
}

export function useBannerCovers(domain: BannerDomain): string[] {
  const [covers, setCovers] = useState<string[]>([]);
  useEffect(() => {
    let alive = true;
    load(domain).then((c) => alive && setCovers(c));
    return () => {
      alive = false;
    };
  }, [domain]);
  return covers;
}
