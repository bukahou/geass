/**
 * 公开页的网页里直接带上的数据: 服务端先替浏览器取一遍公开接口, 随网页一起给出去 —— 打开就有内容。
 *
 * 用法 (页面是服务端组件):
 *   export const revalidate = 60;
 *   const snapshot = await takeSnapshot("首页", { movies: (options) => fetchReleased("movie", options) });
 *   return <SomePage snapshot={snapshot} />;      // 页面里各块把 snapshot?.movies 交给 useSection
 *
 * ⭐ 网页由 Next 在后台按 revalidate 重做, 每次请求都立刻拿到现成的那份 —— ⛔ 不在请求路上等后端。
 *   (存活 / 就绪检查请求的也是页面, 等后端就等于后端一出问题网页服务也跟着被判成不健康。)
 * ⭐ 每块各取各的: 这次没取到的用上一次取到的, 从没取到过的不带 (浏览器照常自己取)。
 *   一块都没取到就抛出 —— Next 继续用上一份网页、过一会儿再试。⛔ 不把「没取到」缓存下来顶掉好的。
 * ⭐ 构建阶段一律不取: 构建机不一定连得上接口, 也不能把构建那一刻的数据写死进镜像。
 * ⚠️ 这里拿到的东西会原样出现在每个人的网页源码里: 只放公开接口, ⛔ 不带任何登录信息。
 *   (请求层只在浏览器里读登录令牌, 服务端没有。) 混进私密内容的那一块整块不带。
 */
import type { AxiosRequestConfig } from "axios";
import { PHASE_PRODUCTION_BUILD } from "next/constants";
import type { MediaType } from "@/api/v2/generated/model";
import { privateDomain } from "@/components/browse/domains";
import type { Seed, Snapshot } from "@/components/desk/seed";

/** 每块最多等多久。在后台重做, 不影响打开速度; 只是别让一个挂住的接口拖住其余几块 */
const BLOCK_TIMEOUT_MS = 5000;

/** 每块怎么取; options 是这里给的取数选项 (时限), 要原样传给请求 */
export type Loaders<T> = { [K in keyof T]: (options: AxiosRequestConfig) => Promise<T[K]> };

/** 每一块上一次取到的 (键 = 页面 + 块名); 只在本进程里, 重启就没了 */
const lastGood = new Map<string, Seed<unknown>>();

const PRIVATE_TYPES = new Set<MediaType>(privateDomain.types.map((t) => t.mediaType));

/** 不能放进公开网页的理由; 没有就是 null。后端说有一部分没取到的也不放: 残缺的不该给所有人看一分钟 */
export function unfitReason(value: unknown): string | null {
  if (Array.isArray(value)) {
    for (const item of value) {
      const reason = unfitReason(item);
      if (reason) return reason;
    }
    return null;
  }
  if (typeof value !== "object" || value === null) return null;
  for (const [key, inner] of Object.entries(value)) {
    if (key === "missing" && Array.isArray(inner) && inner.length > 0) return "有一部分没取到";
    const types = key === "mediaType" ? [inner] : key === "mediaTypes" && Array.isArray(inner) ? inner : [];
    if (types.some((type) => PRIVATE_TYPES.has(type))) return "混进了私密内容";
    const reason = unfitReason(inner);
    if (reason) return reason;
  }
  return null;
}

export async function takeSnapshot<T extends object>(page: string, loaders: Loaders<T>): Promise<Snapshot<T> | null> {
  if (process.env.NEXT_PHASE === PHASE_PRODUCTION_BUILD) return null;
  const takenAt = Date.now();
  const names = Object.keys(loaders) as (keyof T & string)[];
  const snapshot: Snapshot<T> = {};
  const failed: string[] = [];
  await Promise.all(
    names.map(async (name) => {
      try {
        const value = await loaders[name]({ signal: AbortSignal.timeout(BLOCK_TIMEOUT_MS) });
        const reason = unfitReason(value);
        if (reason) throw new Error(reason);
        snapshot[name] = { data: value, takenAt };
        lastGood.set(`${page}:${name}`, snapshot[name]);
      } catch (e) {
        snapshot[name] = lastGood.get(`${page}:${name}`) as Seed<T[typeof name]> | undefined;
        failed.push(`${name}: ${e instanceof Error ? e.message : String(e)}`);
      }
    }),
  );
  if (failed.length < names.length) {
    if (failed.length > 0) console.warn(`[网页带数据] ${page}有 ${failed.length} 块没取到, 先用上一次的:`, failed.join("; "));
    return snapshot;
  }
  // next dev 没有「上一份」可用, 每次打开都现做: 退回骨架, 由浏览器自己取
  if (process.env.NODE_ENV === "development") return null;
  throw new Error(`${page}要带的数据一块都没取到, 继续用上一份网页: ${failed.join("; ")}`);
}
