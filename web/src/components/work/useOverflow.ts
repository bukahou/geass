"use client";

/**
 * 一段被截成几行的文字到底有没有被截掉 —— 没截掉就不出「展开」(一个点了没变化的按钮比没有更糟)。
 * ⚠️ 量的是截断状态下的 scrollHeight 与 clientHeight; 宽度变了重新量 (换行数会变)。
 */
import { useCallback, useEffect, useRef, useState } from "react";

export function useOverflow<T extends HTMLElement>(content: unknown) {
  const el = useRef<T | null>(null);
  const [overflowing, setOverflowing] = useState(false);
  const measure = useCallback(() => {
    const node = el.current;
    if (node) setOverflowing(node.scrollHeight > node.clientHeight + 1);
  }, []);
  useEffect(() => {
    const node = el.current;
    if (!node) return;
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(node);
    return () => ro.disconnect();
  }, [content, measure]);
  return [el, overflowing] as const;
}
