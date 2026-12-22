/** 分页列表共用的几件: 翻页、没有结果、翻过了头 (作品页、画质页) */
import Link from "next/link";
import type { ReactNode } from "react";
import { formatCount } from "./format";
import grid from "./PageGrid.module.css";
import s from "./ListParts.module.css";

interface Paged {
  page: number;
  pageCount: number;
}

/** 带页码的地址; 第 1 页不写进地址 */
type HrefOf = (page: number | undefined) => string;

export function Pager({ page: { page, pageCount }, hrefOf }: { page: Paged; hrefOf: HrefOf }) {
  const to = (n: number) => hrefOf(n > 1 ? n : undefined);
  return (
    <nav className={s.pager} aria-label="翻页">
      <span>
        第 {formatCount(page)} 页，共 {formatCount(pageCount)} 页
      </span>
      {page > 1 && (
        <Link href={to(page - 1)} className={s.pageButton} rel="prev">
          上一页
        </Link>
      )}
      {page < pageCount && (
        <Link href={to(page + 1)} className={s.pageButton} rel="next">
          下一页
        </Link>
      )}
    </nav>
  );
}

export function Empty({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className={s.empty}>
      <b>{title}</b>
      <span>{children}</span>
    </div>
  );
}

/** 地址里的页码超过了最后一页 */
export function PastLastPage({ page: { page, pageCount }, hrefOf }: { page: Paged; hrefOf: HrefOf }) {
  return (
    <Empty title={`没有第 ${formatCount(page)} 页`}>
      一共 {formatCount(pageCount)} 页。
      <Link href={hrefOf(pageCount > 1 ? pageCount : undefined)} className={grid.more}>
        去最后一页
      </Link>
    </Empty>
  );
}

export const ClearFilters = ({ href }: { href: string }) => (
  <Link href={href} className={grid.more}>
    清空筛选
  </Link>
);
