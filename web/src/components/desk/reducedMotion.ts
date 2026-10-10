"use client";

/**
 * 「减少动态效果」(系统设置 prefers-reduced-motion) —— G-06。
 *
 * ⭐ CSS 那侧在 globals.css 一条全局规则统一关掉过渡与动画; 这里管 CSS 管不到的两类:
 *   ① JS 发起的平滑滚动 (scrollTo({behavior:"smooth"}) 不受 CSS scroll-behavior 影响)
 *   ② 自动轮播这种"自己会动"的内容 (WCAG 2.2.2: 用户不能被迫看着它动)
 */
import { useEffect, useState } from "react";

const QUERY = "(prefers-reduced-motion: reduce)";

export function prefersReducedMotion(): boolean {
  return typeof window !== "undefined" && window.matchMedia?.(QUERY).matches === true;
}

/** 平滑滚动的 behavior: 减少动态效果时直接跳 */
export const smoothOrInstant = (): ScrollBehavior => (prefersReducedMotion() ? "auto" : "smooth");

/** 订阅式: 用户在系统里切换设置时跟着变 */
export function useReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    const mq = window.matchMedia?.(QUERY);
    if (!mq) return;
    setReduced(mq.matches);
    const on = (e: MediaQueryListEvent) => setReduced(e.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, []);
  return reduced;
}
