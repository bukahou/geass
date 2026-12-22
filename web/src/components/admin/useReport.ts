"use client";

/**
 * 一页一个接口的取数: 换条件 (key) 时先留着上一份, 新的到了再换 —— 不闪回骨架。
 * 失败时交给页面显示重试。
 */
import { useState } from "react";
import { useSection } from "@/components/desk";

export function useReport<T>(load: () => Promise<T>, key: number | string = 0): { data: T | null; loading: boolean; failed: boolean; reload: () => void } {
  const { state, reload } = useSection(load, key);
  const [kept, setKept] = useState<T | null>(null);
  if (state.status === "loaded" && state.data !== kept) setKept(state.data);
  return { data: state.status === "loaded" ? state.data : kept, loading: state.status === "loading", failed: state.status === "failed", reload };
}
