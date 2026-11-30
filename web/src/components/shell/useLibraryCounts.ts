"use client";

/**
 * 各类作品的数量 (顶栏的「动漫 104」、分类页标题旁的数字) —— 一次 /browse/library。
 *
 * ⭐ 整站共用一次请求: 结果按"当前登录身份"缓存在模块里, 切页不重取。
 *   身份一变 (登录 / 退出 / 换账号) 就重取 —— 有没有私密权限, 返回的分段不同。
 * ⭐ 取不到就是 null: 调用方不显示数字, ⛔ 不显示 0。
 */
import { useEffect, useState } from "react";
import { getLibraryOverview } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";

type Counts = Map<MediaType, number>;

let cache: { who: string; promise: Promise<Counts | null> } | null = null;

function load(who: string): Promise<Counts | null> {
  if (cache?.who !== who) {
    cache = {
      who,
      promise: getLibraryOverview().then(
        (o) => new Map((o?.sections ?? []).map((s) => [s.mediaType, s.count])),
        () => {
          cache = null; // 失败不缓存: 下次用到再试
          return null;
        },
      ),
    };
  }
  return cache.promise;
}

export function useLibraryCounts(): Counts | null {
  const hydrated = useAuthHydrated();
  const who = useAuthStore((s) => (s.isAuthenticated ? (s.user?.id ?? "?") : ""));
  const [counts, setCounts] = useState<Counts | null>(null);
  useEffect(() => {
    // ⚠️ 登录态读回之前不取: 否则已登录的人会先按访客取一次、读回后再取一次
    if (!hydrated) return;
    let stale = false;
    load(who).then((c) => !stale && setCounts(c));
    return () => {
      stale = true;
    };
  }, [who, hydrated]);
  return counts;
}
