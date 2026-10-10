"use client";

import { useEffect } from "react";
import { useToastStore } from "@/store/toastStore";

/** 挂在外壳上的提示条 —— 屏幕底部居中, 约 2.2 秒后消失 */
export function Toaster() {
  const { message, seq, clear } = useToastStore();
  useEffect(() => {
    if (!message) return;
    const t = setTimeout(clear, 2200);
    return () => clearTimeout(t);
  }, [message, seq, clear]);
  if (!message) return null;
  return (
    <div
      role="status"
      aria-live="polite"
      className="fixed bottom-24 left-1/2 z-[90] -translate-x-1/2 rounded-panel bg-cta-fill px-4 py-2.5 text-caption text-cta-ink shadow-lg min-[600px]:bottom-10"
    >
      {message}
    </div>
  );
}
