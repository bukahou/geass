/**
 * 一张浮起的卡 —— 全站统一的【模块外壳】。真理源: iOS `DeskCard`。
 *
 * ⭐ 三层界限用三种手段 (iOS 2026-09-12 定下的):
 *   · 模块之间 → 就是它: raised 底 + 0.5px 卡沿 + 12px 圆角 + 卡间实空隙
 *   · 模块内分组 → 独立小卡 + 身份标
 *   · 条目之间 → 只用间距
 * ⛔ 不要用一条细线去分模块 —— 那和另外两层用的是同一种手段, 眼睛没有层级可依,
 *   结果哪儿都像边界、哪儿也都不像。
 *
 * ⚠️ 标题不参与滚动 (scrolls 时) —— 它是这张卡的锚, 滚走了就不知道在看什么。
 */
import type { ReactNode } from "react";
import { cn } from "./cn";

interface DeskCardProps {
  title?: ReactNode;
  /** 标题右侧: 计数 / "全部 ›" 这类入口 */
  trailing?: ReactNode;
  /** 卡自己滚 (内容区独立滚动, 标题固定) —— "滚一个不动另一个"才是真正的模块分区 */
  scrolls?: boolean;
  className?: string;
  bodyClassName?: string;
  children: ReactNode;
}

export function DeskCard({ title, trailing, scrolls = false, className, bodyClassName, children }: DeskCardProps) {
  const hasHeader = title !== undefined || trailing !== undefined;
  return (
    <section
      className={cn(
        "flex min-w-0 flex-col rounded-desk-card border-[0.5px] border-desk-line bg-desk-raised",
        className,
      )}
    >
      {hasHeader && (
        <header className="flex items-baseline gap-1.5 px-3 pb-2 pt-3">
          {title !== undefined && (
            <h2 className="font-desk-serif text-desk-section font-extrabold text-desk-ink">{title}</h2>
          )}
          <span className="flex-1" />
          {trailing !== undefined && (
            <span className="font-desk-mono text-desk-more text-desk-muted">{trailing}</span>
          )}
        </header>
      )}
      <div
        className={cn(
          "min-w-0 px-3 pb-3",
          !hasHeader && "pt-3",
          scrolls && "min-h-0 flex-1 overflow-y-auto",
          bodyClassName,
        )}
      >
        {children}
      </div>
    </section>
  );
}
