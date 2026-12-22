"use client";

/**
 * 有没保存的改动时先问再走 —— 关侧板、点遮罩、Esc、取消、换一部都经过 leave(); 浏览器的后退在这里拦; 刷新与关标签页只能用浏览器自带的提示。
 * ⭐ 问的框是页面里的 (LeaveDialog)。同一时间只有一个编辑表单开着, 所以全局一份就够。
 */
import { useEffect } from "react";
import { create } from "zustand";

interface LeaveGuard {
  dirty: boolean;
  /** 正在问: 选了「不保存」之后要做的事 */
  pending: (() => void) | null;
}

export const useLeaveGuard = create<LeaveGuard>()(() => ({ dirty: false, pending: null }));

const { getState, setState } = useLeaveGuard;

/** 要离开正在改的这一部。正在问的时候再来一次 (又按了 Esc、又点了遮罩) = 不走了 */
export function leave(action: () => void) {
  const { dirty, pending } = getState();
  if (pending) stay();
  else if (dirty) setState({ pending: action });
  else action();
}

export const stay = () => setState({ pending: null });

/** 不要这些改动了 */
export function discard() {
  const { pending } = getState();
  setState({ dirty: false, pending: null });
  pending?.();
}

/** 已经存上了: 接下来换页不用再问 */
export const settled = () => setState({ dirty: false, pending: null });

/** 浏览器历史里现在是第几条; 不支持 Navigation API 的浏览器给 undefined */
const historyIndex = () => (window as { navigation?: { currentEntry?: { index: number } | null } }).navigation?.currentEntry?.index;

export function useUnsaved(dirty: boolean) {
  useEffect(() => setState({ dirty }), [dirty]);
  useEffect(() => settled, []);
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      if (getState().dirty) e.preventDefault();
    };
    // 后退时地址已经变了: 先原样退回来 (路由还没来得及处理), 问过再走。捕获阶段才赶在路由之前
    const here = historyIndex();
    let returning = false;
    const onPop = (e: PopStateEvent) => {
      if (returning) {
        returning = false;
        e.stopImmediatePropagation();
        return;
      }
      if (!getState().dirty) return;
      e.stopImmediatePropagation();
      const now = historyIndex();
      const back = here !== undefined && now !== undefined && now !== here ? here - now : 1;
      returning = true;
      history.go(back);
      setState({ pending: () => history.go(-back) });
    };
    window.addEventListener("beforeunload", warn);
    window.addEventListener("popstate", onPop, true);
    return () => {
      window.removeEventListener("beforeunload", warn);
      window.removeEventListener("popstate", onPop, true);
    };
  }, [dirty]);
}
