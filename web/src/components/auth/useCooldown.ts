"use client";

/**
 * 验证码"重新发送"的冷却 (秒)。
 * ⚠️ 这只是防连点的界面节流; 真正的发送频率限制在后端 (前端的计时刷新页面就没了)。
 */
import { useEffect, useState } from "react";

export function useCooldown(seconds = 60): { left: number; start: () => void } {
  const [left, setLeft] = useState(0);
  useEffect(() => {
    if (left <= 0) return;
    const timer = setTimeout(() => setLeft((n) => n - 1), 1000);
    return () => clearTimeout(timer);
  }, [left]);
  return { left, start: () => setLeft(seconds) };
}
