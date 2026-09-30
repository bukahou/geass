/**
 * 范围胶囊 —— 片库的类型选择、音声的"全部 │ 音声 喊麦 │ 标签…"都是它。
 * 真理源: iOS `ScopeChip`。
 *
 * ⭐ 选中 = 墨底反色 (cta), 未选 = 描边。⛔ 选中态不用琥珀 ——
 *   琥珀只表达"正在进行", "选中了哪个筛选"不是进行中的事。
 * ⚠️ 用 aria-pressed 而不是只靠颜色表达选中: 读屏和色弱用户都要能分辨。
 */
import type { ReactNode } from "react";
import { cn } from "./cn";

interface ScopeChipProps {
  selected: boolean;
  onClick: () => void;
  children: ReactNode;
  /** 计数 —— ⚠️ 私密入口【不显示】数量 (iOS 设计: 外层不暴露有多少) */
  count?: number;
  /** 前置小圆点 —— 目前只有私密入口用 (restricted 紫) */
  dot?: "restricted";
}

export function ScopeChip({ selected, onClick, children, count, dot }: ScopeChipProps) {
  return (
    <button
      type="button"
      aria-pressed={selected}
      onClick={onClick}
      className={cn(
        "inline-flex shrink-0 items-center gap-1.5 rounded-full border-[0.5px] px-3 py-1 text-desk-caption",
        "transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-desk-accent",
        selected
          ? "border-desk-cta-fill bg-desk-cta-fill text-desk-cta-ink"
          : "border-desk-line bg-transparent text-desk-muted hover:text-desk-ink",
      )}
    >
      {dot === "restricted" && <span aria-hidden className="size-1.5 rounded-full bg-desk-restricted" />}
      <span>{children}</span>
      {count !== undefined && (
        <span className={cn("font-desk-mono text-desk-numeric", selected ? "opacity-70" : "text-desk-faint")}>
          {count}
        </span>
      )}
    </button>
  );
}
