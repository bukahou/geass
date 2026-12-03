/**
 * 同一页上几块要同一份数据时 (季度清单、题材清单、代表作…) 只请求一次: 按键缓存这次会话里的结果。
 *
 * ⭐ 只用于公开的、与"我是谁"无关的清单; 结果 10 分钟后过期, 失败不缓存 (下次用到再试)。
 * ⭐ 顺序与内容都原样来自后端, 这里只是少发几次同样的请求。
 */
const TTL_MS = 10 * 60 * 1000;
const cache = new Map<string, { at: number; promise: Promise<unknown> }>();

export function sharedLoad<T>(key: string, load: () => Promise<T>): Promise<T> {
  const hit = cache.get(key);
  if (hit && Date.now() - hit.at < TTL_MS) return hit.promise as Promise<T>;
  const promise = load();
  cache.set(key, { at: Date.now(), promise });
  promise.catch(() => cache.delete(key));
  return promise;
}
