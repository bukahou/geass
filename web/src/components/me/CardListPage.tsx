"use client";

/**
 * 收藏 / 在追 —— 同一个形状: 类型筛选 + 海报网格 (滚动加载)。
 * ⭐ 两者是两件事 (契约): 收藏 = "我留下了它", 在追 = "我打算看" (组织关系, 不是订阅通知)。
 * ⭐ 页名就是「我的」里的页签, 这里不再放大标题。
 */
import { Suspense, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";
import type { ContentDomain, MediaCard, MediaCardPage, MediaType } from "@/api/v2/generated/model";
import { PosterGrid } from "@/components/video/PosterGrid";
import { MeTypeChips, useMeTypes } from "./MeTypeChips";
import type { MeTypeSet } from "./meTypes";
import s from "./Me.module.css";

interface CardListPageProps {
  types: MeTypeSet;
  load: (p: { domain: ContentDomain; mediaType?: MediaType; limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 领域: 「我的」= public (缺省); 私密区的「我的私密」= private */
  domain?: ContentDomain;
  /** 卡片左上角的强调色角标 (在追: 「新 N 集」) */
  highlightFor?: (card: MediaCard) => string | undefined;
  /** 空列表时说什么 */
  emptyText: string;
  /** 网格上方另放的东西 (在追: 「更新了」) */
  top?: ReactNode;
}

export function CardListPage(props: CardListPageProps) {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <CardListContent {...props} />
    </Suspense>
  );
}

function CardListContent({ types, load, highlightFor, domain = "public", emptyText, top }: CardListPageProps) {
  const allowed = useMeTypes(types, domain);
  const raw = useSearchParams().get("type");
  const type = allowed.find((mt) => mt === raw) ?? null;
  return (
    <>
      {top}
      <div className={s.bar}>
        <MeTypeChips types={allowed} current={type} />
      </div>
      {/* key 随筛选变: 条件一变整张网格重建, 游标一并清空 */}
      <PosterGrid
        key={type ?? "all"}
        highlightFor={highlightFor}
        badgeFor={() => undefined}
        emptyText={emptyText}
        loadPage={(cursor) => load({ domain, mediaType: type ?? undefined, limit: 40, cursor })}
      />
    </>
  );
}

/** 「我的」页里一段的小标题 */
export function MeSection({ title, count, children }: { title: string; count?: number; children: ReactNode }) {
  return (
    <section style={{ marginBottom: 40 }}>
      <div className={s.secH}>
        <h2>{title}</h2>
        {count !== undefined && <span>{count}</span>}
      </div>
      {children}
    </section>
  );
}
