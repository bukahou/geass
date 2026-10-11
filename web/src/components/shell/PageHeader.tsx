/**
 * 页头: [头像] eyebrow + 衬线大标题 + 副标题 / 计数 …… 右侧动作。
 * ⭐ 改版 (B5, 按设计稿): 与页面内容同一容器宽度、无分隔线 —— 标题是页面的一部分, 不是一条工具栏。
 */
import type { ReactNode } from "react";

export function PageHeader({
  eyebrow,
  title,
  sub,
  leading,
  actions,
}: {
  eyebrow?: string;
  title: string;
  /** 标题右侧的说明或计数 (与标题基线对齐) */
  sub?: ReactNode;
  /** 标题左侧 (如歌手头像) */
  leading?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    // ⚠️ flex-wrap + 标题最小宽度: 操作区 (如日记的月份按钮) 在窄屏上换到下一行, ⛔ 不把标题挤成一字一行
    <header className="mx-auto flex w-full max-w-[1600px] flex-wrap items-center gap-x-5 gap-y-3 px-4 pt-6 min-[900px]:px-8">
      {leading}
      <div className="flex min-w-[min(100%,12rem)] flex-1 flex-col gap-1.5">
        {eyebrow && <span className="eyebrow">{eyebrow}</span>}
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h1 className="font-serif text-page font-black leading-tight text-ink">{title}</h1>
          {sub && <span className="text-caption text-faint">{sub}</span>}
        </div>
      </div>
      {actions && <div className="flex items-center gap-1">{actions}</div>}
    </header>
  );
}
