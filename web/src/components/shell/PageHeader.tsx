/**
 * 页头: eyebrow + 衬线大标题 + 右侧动作。真理源: iOS 各 tab 的 header。
 * ⚠️ 页头固定, ⛔ 不参与任何一个模块的滚动。
 */
import type { ReactNode } from "react";

export function PageHeader({ eyebrow, title, actions }: { eyebrow?: string; title: string; actions?: ReactNode }) {
  return (
    <header className="flex items-end gap-3 border-b-[0.5px] border-line px-4 pb-3 pt-4">
      <div className="flex min-w-0 flex-col gap-0.5">
        {eyebrow && <span className="eyebrow">{eyebrow}</span>}
        <h1 className="font-serif text-page font-black leading-tight text-ink">{title}</h1>
      </div>
      <span className="flex-1" />
      {actions && <div className="flex items-center gap-1 pb-1">{actions}</div>}
    </header>
  );
}
