"use client";

/**
 * 维度结果页 —— 点作品页上的「工作室 X」「导演 X」、相关货架的「全部」进来 (/video/by · /private/by)。
 *
 * 网址: ?type=anime&field=studio&value=MAPPA&label=工作室
 * ⭐ 直接打 GET /api/v2/browse/by-facet, 游标无限滚动。
 * ⭐ 维度名用【后端下发的】(label 参数, 来自作品详情的 facet.label); 拿不到才用前端翻译兜底 ——
 *   同一个维度在不同类型下叫法不同 (studio: 动漫「工作室」/ 3D「社团」)。
 * ⭐ 数量: 接口不给总数, 全部翻完才显示张数 —— ⛔ 不报一个不准的数。
 */
import { useState } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { browseByFacet } from "@/api/v2/generated/browse/browse";
import type { FacetField, MediaType } from "@/api/v2/generated/model";
import { Badge, SectionEmpty, gridColumns, useMediaTypeLabel } from "@/components/desk";
import { PageHeader, Wrap } from "@/components/shell/PageHeader";
import { PosterGrid } from "@/components/video/PosterGrid";
import { InfiniteRows } from "./VoiceRows";
import type { Domain } from "./domain";

const PAGE_SIZE = 40;

export function FacetResults({ domain }: { domain: Domain }) {
  const q = useSearchParams();
  const w = useTranslations("work");
  const b = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const [total, setTotal] = useState<number | undefined>(undefined);
  const type = q.get("type") as MediaType | null;
  const field = q.get("field") as FacetField | null;
  const value = q.get("value");
  const src = domain.types.find((x) => x.mediaType === type);
  if (!type || !field || !value || !src) {
    return (
      <Wrap>
        <SectionEmpty title={b("grid.empty")} />
      </Wrap>
    );
  }
  const label = q.get("label") || (w.has(`facet.${field}`) ? w(`facet.${field}`) : field);
  const loadPage = (cursor?: string) => browseByFacet({ mediaType: type, field, value, limit: PAGE_SIZE, cursor });
  return (
    <Wrap>
      <PageHeader
        back={{ href: domain.browseHref(type), label: typeLabel(type) }}
        title={value}
        count={total}
        sub={<Badge tone="line">{label}</Badge>}
      />
      {src.homeAs === "rows" ? (
        <InfiniteRows key={`${type}-${field}-${value}`} loadPage={loadPage} />
      ) : (
        <PosterGrid key={`${type}-${field}-${value}`} skeletonType={type} columns={gridColumns(type)} loadPage={loadPage} onTotal={setTotal} />
      )}
    </Wrap>
  );
}
