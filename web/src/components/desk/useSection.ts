"use client";

/**
 * 一个区块的取数状态 —— 首页每块各取各的, 一块失败只重试那一块。
 *
 * ⭐ 为什么不是整页一个 loading: 首页三块打三个不同的端点, 快慢不一、成败各异。
 *   整页等最慢的那个 = 用户看着空白等; 整页因一个失败报错 = 另外两块白白丢掉。
 */
import { useCallback, useEffect, useState } from "react";

export type SectionState<T> =
  | { status: "loading" }
  | { status: "loaded"; data: T }
  | { status: "failed" };

/**
 * @param refreshKey 页头"刷新"的计数, 或者能认出"取的是哪一份"的字串 —— 它一变, 所有区块各自重取一次。
 *   ⭐ 用一个数字而不是回调注册: 区块不需要知道谁在刷新它, 页面也不需要持有每块的 reload。
 */
export function useSection<T>(
  load: () => Promise<T>,
  refreshKey: number | string = 0,
): { state: SectionState<T>; reload: () => void } {
  const [state, setState] = useState<SectionState<T>>({ status: "loading" });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    // ⚠️ 组件卸载或重试之后, 迟到的旧响应不许覆盖新状态
    let stale = false;
    setState({ status: "loading" });
    load().then(
      (data) => !stale && setState({ status: "loaded", data }),
      () => !stale && setState({ status: "failed" }),
    );
    return () => {
      stale = true;
    };
    // ⚠️ load 故意不进依赖: 调用方每次渲染都会传一个新函数, 放进去就是无限重取。
    //   重取只由 attempt (这一块的重试) 与 refreshKey (整页刷新) 触发。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [attempt, refreshKey]);

  const reload = useCallback(() => setAttempt((n) => n + 1), []);
  return { state, reload };
}
