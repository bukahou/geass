"use client";

/**
 * 各类作品的数量 (左边栏的「动画 104」、分类页标题旁的数字) 与「有新集的部数」—— 一次 /browse/library。
 *
 * ⭐ 整站共用一次请求: 结果按"当前登录身份"缓存在模块里, 切页不重取。
 *   身份一变 (登录 / 退出 / 换账号) 就重取 —— 有没有私密权限, 返回的分段不同。
 * ⭐ 取不到就是 null: 调用方不显示数字, ⛔ 不显示 0。有几类没取到时, 首页 / 私密首页的「片库一条」说一句并给重试
 *   (useLibraryMissing); 补上之后全站用到这些数的地方一起更新。
 * ⭐ 首页的网页里已经带着访客那一份 (seed): 首帧就有数; 访客整站都用它、不再取, 登录的人先用它、随后换成自己的。
 */
import { useEffect, useMemo, useState } from "react";
import { getLibraryOverview } from "@/api/v2/generated/browse/browse";
import type { ContentDomain, LibraryOverview, LibrarySection, MediaType, MissingPart, YearChart } from "@/api/v2/generated/model";
import type { Refilled, Seed } from "@/components/desk";
import { isFresh } from "@/components/desk/seed";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";
import { typesWith, type TypeRule } from "./typeRules";

type Counts = Map<MediaType, number>;

/**
 * counts = 各类作品数; updates = 在追的作品里有新集的部数, 公开 / 私密各一个合计 (后端加好的; 访客、有一类没取到时没有);
 * missing = 没取到的段;
 * sections = 各类的整段 (私密分类页头部的维度计数与年份跨度); years = 公开 / 私密首页的年份柱图 (后端分好柱、补好空年份; 没给就是 null)
 */
interface Overview {
  counts: Counts;
  updates: Record<ContentDomain, number | null>;
  sections: Map<MediaType, LibrarySection>;
  years: Record<ContentDomain, YearChart | null>;
  missing?: MissingPart[];
}

let cache: { who: string; promise: Promise<Overview | null> } | null = null;

const fetchOverview = async (): Promise<Overview> => readOverview(await getLibraryOverview());

function readOverview(o: LibraryOverview): Overview {
  const sections = o?.sections ?? [];
  return {
    counts: new Map(sections.map((x) => [x.mediaType, x.count])),
    updates: { public: o?.publicUpdates ?? null, private: o?.privateUpdates ?? null },
    sections: new Map(sections.map((x) => [x.mediaType, x])),
    years: { public: o?.publicYears ?? null, private: o?.privateYears ?? null },
    missing: o?.missing,
  };
}

function load(who: string): Promise<Overview | null> {
  if (cache?.who !== who) {
    cache = {
      who,
      promise: fetchOverview().catch(() => {
        cache = null; // 失败不缓存: 下次用到再试
        return null;
      }),
    };
  }
  return cache.promise;
}

/** 正在用这份数据的组件; 补取成功后逐个通知 */
const listeners = new Set<(who: string, o: Overview) => void>();

/** 再取一次, 成功才换掉现在这份 (失败时已经显示的数不动) */
async function refill(who: string): Promise<Refilled> {
  try {
    const o = await fetchOverview();
    cache = { who, promise: Promise.resolve(o) };
    listeners.forEach((notify) => notify(who, o));
    return o;
  } catch {
    return null;
  }
}

/** 没登录的人 */
const VISITOR = "";
const useWho = () => useAuthStore((s) => (s.isAuthenticated ? (s.user?.id ?? "?") : VISITOR));

/** undefined = 还没取回来, null = 没取到 */
function useOverview(seed?: Seed<LibraryOverview>): Overview | null | undefined {
  const hydrated = useAuthHydrated();
  const who = useWho();
  const [overview, setOverview] = useState<Overview | null>();
  const seeded = useMemo(() => (seed ? readOverview(seed.data) : null), [seed]);
  // ⚠️ 放在取数的 effect 之前: 登录态读回之后左边栏就要取数, 这时访客那一份已经在缓存里
  useEffect(() => {
    if (seed && seeded && !cache && isFresh(seed)) cache = { who: VISITOR, promise: Promise.resolve(seeded) };
  }, [seed, seeded]);
  useEffect(() => {
    // ⚠️ 登录态读回之前不取: 否则已登录的人会先按访客取一次、读回后再取一次
    if (!hydrated) return;
    let stale = false;
    load(who).then((o) => !stale && setOverview(o));
    const onRefilled = (whose: string, o: Overview) => whose === who && setOverview(o);
    listeners.add(onRefilled);
    return () => {
      stale = true;
      listeners.delete(onRefilled);
    };
  }, [who, hydrated]);
  return overview ?? seeded ?? overview;
}

/** @param seed 网页里已经带着的片库目录 (访客那一份) */
export function useLibraryCounts(seed?: Seed<LibraryOverview>): Counts | null {
  return useOverview(seed)?.counts ?? null;
}

/**
 * 这几类里没取到的段, 与再取一次。说不出是哪一类的那种 (unspecified) 总是带上。
 * ⭐ 只说调用方自己管的那几类: 公开的页面上不出现私密类型的名字。
 */
export function useLibraryMissing(types: MediaType[]): { missing: MissingPart[]; refill: () => Promise<Refilled> } {
  const who = useWho();
  const missing = useOverview()?.missing?.filter((p) => !p.mediaType || types.includes(p.mediaType)) ?? [];
  return { missing, refill: () => refill(who) };
}

/** 某一类的整段 (同一次 /browse/library): 私密分类页头部那一句的维度计数与年份跨度。取不到时 null。 */
export function useLibrarySection(type: MediaType): LibrarySection | null {
  return useOverview()?.sections.get(type) ?? null;
}

/** 公开 / 私密首页「片库一条」的年份柱图 (同一次 /browse/library; 分柱、补空年份、叠的顺序都由后端定)。取不到 / 没给时 null。 */
export function useYearChart(domain: ContentDomain, seed?: Seed<LibraryOverview>): YearChart | null {
  return useOverview(seed)?.years[domain] ?? null;
}

/**
 * 在追的作品里有新集的部数 —— 左边栏「在追」旁的记号。公开与私密的在追各记各的, 合计由后端给。
 * 取不到 / 访客时为 null, 为 0 时调用方也不显示。
 */
export function useUpdatesCount(domain: ContentDomain): number | null {
  return useOverview()?.updates[domain] ?? null;
}

/** 这个领域里能收藏 / 能追 / 记历史的类型 (同一次 /browse/library)。undefined = 还没取回来, null = 没取到 */
export function useTypesWith(rule: TypeRule, domain: ContentDomain): MediaType[] | null | undefined {
  const overview = useOverview();
  return useMemo(() => overview && typesWith([...overview.sections.values()], rule, domain), [overview, rule, domain]);
}

/** 各类的整段, 按类查 (卡片上的记号要逐类看能不能追 / 收藏); 取不到时 null */
export function useLibrarySections(): Map<MediaType, LibrarySection> | null {
  return useOverview()?.sections ?? null;
}
