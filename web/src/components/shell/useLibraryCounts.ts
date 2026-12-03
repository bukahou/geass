"use client";

/**
 * 各类作品的数量 (左边栏的「动画 104」、分类页标题旁的数字) 与「有新集的部数」—— 一次 /browse/library。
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

/** counts = 各类作品数; updates = 在追的作品里有新集的部数 (后端只对登录的人给, 访客为 null) */
interface Overview {
  counts: Counts;
  updates: number | null;
}

let cache: { who: string; promise: Promise<Overview | null> } | null = null;

function load(who: string): Promise<Overview | null> {
  if (cache?.who !== who) {
    cache = {
      who,
      promise: getLibraryOverview().then(
        (o) => {
          const sections = o?.sections ?? [];
          const withUpdates = sections.filter((x) => x.updates !== undefined);
          return {
            counts: new Map(sections.map((x) => [x.mediaType, x.count])),
            // ⭐ 后端按段给「有新集的数量」, 这里只是把各段加起来 —— 纯展示用的合计
            updates: withUpdates.length ? withUpdates.reduce((n, x) => n + (x.updates ?? 0), 0) : null,
          };
        },
        () => {
          cache = null; // 失败不缓存: 下次用到再试
          return null;
        },
      ),
    };
  }
  return cache.promise;
}

function useOverview(): Overview | null {
  const hydrated = useAuthHydrated();
  const who = useAuthStore((s) => (s.isAuthenticated ? (s.user?.id ?? "?") : ""));
  const [overview, setOverview] = useState<Overview | null>(null);
  useEffect(() => {
    // ⚠️ 登录态读回之前不取: 否则已登录的人会先按访客取一次、读回后再取一次
    if (!hydrated) return;
    let stale = false;
    load(who).then((o) => !stale && setOverview(o));
    return () => {
      stale = true;
    };
  }, [who, hydrated]);
  return overview;
}

export function useLibraryCounts(): Counts | null {
  return useOverview()?.counts ?? null;
}

/** 在追的作品里有新集的部数 —— 左边栏「在追」旁的记号。取不到 / 访客时为 null, 为 0 时调用方也不显示 */
export function useUpdatesCount(): number | null {
  return useOverview()?.updates ?? null;
}
