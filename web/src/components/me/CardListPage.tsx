"use client";

/**
 * 收藏 / 在追 —— 同一个形状: 类型筛选 + 海报网格 (滚动加载)。
 * ⭐ 两者是两件事 (契约): 收藏 = "我留下了它", 在追 = "我打算看" (组织关系, 不是订阅通知)。
 * ⭐ 头部的数量 = 不筛选时翻完全部页的张数 (列表接口没有总数; 没翻完不显示, ⛔ 不显示一个不准的数);
 *   底图 = 调用方指定的那部 (在追: 「更新了」的第一部), 没有就取网格的第一张。
 */
import { Suspense, useState, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ContentDomain, MediaCard, MediaCardPage, MediaType } from "@/api/v2/generated/model";
import { ShelfRow } from "@/components/desk";
import { PosterGrid } from "@/components/video/PosterGrid";
import { MeTypeChips, useMeTypes } from "./MeTypeChips";
import type { MeTypeSet } from "./meTypes";
import { useMeHero } from "./meHero";
import s from "./Me.module.css";

interface CardListPageProps {
  types: MeTypeSet;
  load: (p: { domain: ContentDomain; mediaType?: MediaType; limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 领域: 「我的」= public (缺省); 私密区的「我的私密」= private */
  domain?: ContentDomain;
  /** 空列表时说什么 */
  emptyText: string;
  /** 网格上方另放的东西 (在追: 「更新了」) */
  top?: ReactNode;
  /** 网格的小标题 (在追: 「在追的」) */
  gridTitle?: string;
  /** 头部的一句说明 */
  heroSub?: string;
  /** 头部底图优先用这部 */
  heroFeature?: MediaCard | null;
}

export function CardListPage(props: CardListPageProps) {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <CardListContent {...props} />
    </Suspense>
  );
}

function CardListContent({ types, load, domain = "public", emptyText, top, gridTitle, heroSub, heroFeature }: CardListPageProps) {
  const t = useTranslations("me");
  const allowed = useMeTypes(types, domain);
  const raw = useSearchParams().get("type");
  const type = allowed.find((mt) => mt === raw) ?? null;
  const key = type ?? "all";
  const [total, setTotal] = useState<{ key: string; n: number } | null>(null);
  const [first, setFirst] = useState<MediaCard | null>(null);
  const allTotal = total?.key === "all" ? total.n : undefined;
  useMeHero({ count: allTotal !== undefined ? t("nTitles", { n: allTotal }) : undefined, sub: heroSub, feature: heroFeature ?? first });

  const grid = (
    <>
      <MeTypeChips types={allowed} current={type} />
      {/* key 随筛选变: 条件一变整张网格重建, 游标一并清空 */}
      <PosterGrid
        key={key}
        badgeFor={() => undefined}
        emptyText={emptyText}
        // ⚠️ 回调每次渲染都是新的, 网格的 effect 会反复报同一个数: 值没变就返回原对象, 不触发重渲染
        onTotal={(n) => setTotal((cur) => (cur?.key === key && cur.n === n ? cur : { key, n }))}
        loadPage={async (cursor) => {
          const page = await load({ domain, mediaType: type ?? undefined, limit: 40, cursor });
          if (!cursor && type === null) setFirst(page?.items?.[0] ?? null);
          return page;
        }}
      />
    </>
  );
  const shown = total?.key === key ? total.n : undefined;
  return (
    <>
      {top}
      {gridTitle ? (
        <ShelfRow first={!top} title={gridTitle} sub={shown !== undefined ? t("nTitles", { n: shown }) : undefined} noArrows>
          {grid}
        </ShelfRow>
      ) : (
        <div className={s.body}>{grid}</div>
      )}
    </>
  );
}
