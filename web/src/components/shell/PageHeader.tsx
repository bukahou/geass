/**
 * 页面容器与页头。
 *
 *   ‹ 返回        (可选)
 *   页面标题 104  一句说明                 右侧: 分段切换 / 按钮
 *
 * ⭐ 标题是页面的一部分, 不是一条工具栏: 与内容同一容器宽度、没有分隔线。
 * ⭐ count 是后端给的数量, 原样显示; 取不到就不显示, ⛔ 不显示 0。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { ChevronLeft } from "lucide-react";
import s from "./Page.module.css";

/** 内容区的最大宽度容器 */
export function Wrap({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={className ? `${s.wrap} ${className}` : s.wrap}>{children}</div>;
}

export function PageHeader({
  title,
  count,
  sub,
  eyebrow,
  back,
  leading,
  actions,
}: {
  title: ReactNode;
  count?: number;
  sub?: ReactNode;
  eyebrow?: ReactNode;
  back?: { href: string; label: string };
  /** 标题左侧 (如歌手头像) */
  leading?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <header className={s.head}>
      {leading}
      <div className={s.titles}>
        {back && (
          <Link href={back.href} className={s.back}>
            <ChevronLeft />
            {back.label}
          </Link>
        )}
        {eyebrow && <span className={s.eyebrow}>{eyebrow}</span>}
        <div className={s.line}>
          <h1>{title}</h1>
          {count !== undefined && <span className={s.count}>{count}</span>}
          {sub && <span className={s.sub}>{sub}</span>}
        </div>
      </div>
      {actions && <div className={s.actions}>{actions}</div>}
    </header>
  );
}
