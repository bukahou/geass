"use client";

/**
 * 有没保存的改动时先问再走 —— 关侧板、点遮罩、Esc、取消、换一部都经过 leave(); 浏览器的后退在这里拦; 刷新与关标签页只能用浏览器自带的提示。
 * ⚠️ 拦后退用 Navigation API: 历史还没动就能取消。不能用 popstate —— 它触发时路由的监听已经先跑了 (window 上的事件按注册先后, 捕获阶段也不提前)。
 *   很旧的浏览器没有它, 那里后退会直接离开。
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

/** Navigation API 里用到的几样 (TypeScript 自带的类型里还没有) */
interface TraverseEvent extends Event {
  navigationType: string;
  destination: { key: string; sameDocument: boolean };
}
const navigationApi = () => (window as { navigation?: EventTarget & { traverseTo: (key: string) => void } }).navigation;

export function useUnsaved(dirty: boolean) {
  useEffect(() => setState({ dirty }), [dirty]);
  useEffect(() => settled, []);
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      if (getState().dirty) e.preventDefault();
    };
    const navigation = navigationApi();
    const onNavigate = (event: Event) => {
      const { navigationType, destination } = event as TraverseEvent;
      if (navigationType !== "traverse" || !destination.sameDocument || !event.cancelable || !getState().dirty) return;
      event.preventDefault();
      setState({ pending: () => navigation?.traverseTo(destination.key) });
    };
    window.addEventListener("beforeunload", warn);
    navigation?.addEventListener("navigate", onNavigate);
    return () => {
      window.removeEventListener("beforeunload", warn);
      navigation?.removeEventListener("navigate", onNavigate);
    };
  }, [dirty]);
}
