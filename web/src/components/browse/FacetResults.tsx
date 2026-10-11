"use client";

/**
 * 维度结果页 —— 点作品页上的「工作室 X」「导演 X」「社团 X」进来 (/video/by · /private/by)。
 *
 * 网址: ?type=anime&field=studio&value=MAPPA&label=工作室
 * ⭐ 直接打 GET /api/v2/browse/by-facet, 游标无限滚动 (设计稿里是从已导出的详情里本地筛的, ⛔ 那是假实现)。
 * ⭐ 标题用【后端下发的维度名】(label 参数, 来自作品详情的 facet.label);
 *   拿不到才用前端翻译兜底 —— 同一个维度在不同类型下叫法不同 (studio: 动漫「工作室」/ 3D「社团」),
 *   前端按 field 查表必然对不上 (iOS 2026-10-10 踩过)。
 */
import { useState } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { browseByFacet } from "@/api/v2/generated/browse/browse";
import type { FacetField, MediaType } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { PosterGrid } from "@/components/video/PosterGrid";
import type { Domain } from "./domain";

const PAGE_SIZE = 40;

export function FacetResults({ domain }: { domain: Domain }) {
  const q = useSearchParams();
  const w = useTranslations("work");
  const b = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const [total, setTotal] = useState<number | null>(null);
  const type = q.get("type") as MediaType | null;
  const field = q.get("field") as FacetField | null;
  const value = q.get("value");
  if (!type || !field || !value || !domain.types.some((s) => s.mediaType === type)) {
    return <p className="px-4 py-10 text-center text-caption text-muted">{b("grid.empty")}</p>;
  }
  const label = q.get("label") || (w.has(`facet.${field}`) ? w(`facet.${field}`) : field);
  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-5 px-4 py-6 min-[900px]:px-8">
      <header className="flex flex-col gap-1.5">
        <span className="eyebrow">
          {label} · {typeLabel(type)}
        </span>
        <div className="flex items-baseline gap-2">
          <h1 className="font-serif text-page font-black text-ink">{value}</h1>
          {total !== null && <span className="font-mono text-numeric text-faint">{total}</span>}
        </div>
      </header>
      <PosterGrid
        key={`${type}-${field}-${value}`}
        skeletonType={type}
        loadPage={(cursor) => browseByFacet({ mediaType: type, field, value, limit: PAGE_SIZE, cursor })}
        onTotal={setTotal}
      />
    </div>
  );
}
