"use client";

/**
 * 收藏 / 在追 —— 同一个形状: 类型筛选 + 海报网格 (滚动加载)。
 * ⭐ 两者是两件事 (契约): 收藏 = "我留下了它", 在追 = "我打算看" (组织关系, 不是订阅通知)。
 */
import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ContentDomain, MediaCard, MediaCardPage, MediaType } from "@/api/v2/generated/model";
import { PageHeader } from "@/components/shell/PageHeader";
import { PosterGrid } from "@/components/video/PosterGrid";
import { MeTypeChips, useMeTypes } from "./MeTypeChips";
import type { MeTypeSet } from "./meTypes";

interface CardListPageProps {
  titleKey: "favorites" | "follows";
  types: MeTypeSet;
  load: (p: { domain: ContentDomain; mediaType?: MediaType; limit: number; cursor?: string }) => Promise<MediaCardPage>;
  /** 领域: 「我的」= public (缺省); 私密区的「我的私密」= private */
  domain?: ContentDomain;
  /** 卡片角标 (在追: 「新 N 集」) */
  badgeFor?: (card: MediaCard) => string | undefined;
}

export function CardListPage(props: CardListPageProps) {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <CardListContent {...props} />
    </Suspense>
  );
}

function CardListContent({ titleKey, types, load, badgeFor, domain = "public" }: CardListPageProps) {
  const t = useTranslations("me.links");
  const allowed = useMeTypes(types, domain);
  const raw = useSearchParams().get("type");
  const type = allowed.find((mt) => mt === raw) ?? null;
  return (
    <>
      <PageHeader title={t(titleKey)} />
      <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-6 px-4 py-5 min-[900px]:px-8">
        <MeTypeChips types={allowed} current={type} />
        {/* key 随筛选变: 条件一变整张网格重建, 游标一并清空 */}
        <PosterGrid key={type ?? "all"} badgeFor={badgeFor} loadPage={(cursor) => load({ domain, mediaType: type ?? undefined, limit: 40, cursor })} />
      </div>
    </>
  );
}
