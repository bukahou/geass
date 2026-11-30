"use client";

import { useEffect } from "react";
import { useToastStore } from "@/store/toastStore";
import { usePlayerStore } from "@/store/playerStore";
import { cn } from "@/components/desk/cn";
import s from "./Shell.module.css";

/** 挂在外壳上的提示 —— 屏幕底部居中, 约 2.2 秒后消失; 播放条在时让到它上面 */
export function Toaster() {
  const { message, seq, clear } = useToastStore();
  const playerOn = usePlayerStore((st) => st.queue.length > 0);
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(clear, 2200);
    return () => clearTimeout(timer);
  }, [message, seq, clear]);
  if (!message) return null;
  return (
    <div role="status" aria-live="polite" className={cn(s.toast, playerOn && s.aboveDock)}>
      <span key={seq}>{message}</span>
    </div>
  );
}
