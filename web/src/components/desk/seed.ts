/**
 * 网页里已经带着的数据 (服务端随网页给的那一份公开数据, 见 server/publicSnapshot) 在页面里怎么用。
 */

/** 某一块的那份: 交给 useSection, 首帧就有内容 */
export interface Seed<T> {
  data: T;
  /** 什么时候取的 (毫秒时间戳) */
  takenAt: number;
}

/** 随网页带来的各块; 从没取到过的那块缺着 */
export type Snapshot<T> = { [K in keyof T]?: Seed<T[K]> };

/**
 * 多久以内的直接用、不再取。
 * 平时网页每分钟重做一次, 远小于它; 超过了说明这一块很久没能更新 (后端出过问题), 或这个标签页放了很久。
 */
const FRESH_MS = 10 * 60 * 1000;

export function isFresh(seed: Pick<Seed<unknown>, "takenAt">, now: number = Date.now()): boolean {
  return now - seed.takenAt < FRESH_MS;
}

/** 换个形状 (原始响应 → 这一块要画的东西) */
export function mapSeed<A, B>(seed: Seed<A> | undefined, map: (data: A) => B): Seed<B> | undefined {
  return seed && { data: map(seed.data), takenAt: seed.takenAt };
}
