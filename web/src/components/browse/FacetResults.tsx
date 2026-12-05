"use client";

/**
 * 视频的维度结果页 —— 点作品页上的「工作室 X」「导演 X」、图块、相关片架的「全部」进来 (/video/by)。
 * (私密的维度页另有说明、题材筛选与一起出演的人, 见 private/facet。)
 *
 *   矮头部: 小标签「导演 · 电影」+ 名字 (+ 翻完后的部数), 底图取结果里最靠前的那部
 *   电影 / 剧集是横版卡的墙, 动画是竖版网格 (卡的样子按领域配置)
 *
 * 网址: ?type=anime&field=studio&value=MAPPA&label=工作室
 * ⭐ 直接打 GET /api/v2/browse/by-facet, 游标无限滚动。
 * ⭐ 维度名用【后端下发的】(label 参数, 来自作品详情); 拿不到才用前端的叫法兜底 ——
 *   同一个维度在不同类型下叫法不同 (studio: 动画「工作室」/ 3D「社团」)。
 * ⭐ 数量: 接口不给总数, 全部翻完才显示张数 —— ⛔ 不报一个不准的数。
 */
import { displayName } from "@/components/desk/displayName";
import { useState } from "react";
import { useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { browseByFacet } from "@/api/v2/generated/browse/browse";
import type { FacetField, MediaCard, MediaType } from "@/api/v2/generated/model";
import { SectionEmpty, useMediaTypeLabel } from "@/components/desk";
import { useCrumbs } from "@/components/shell/chrome";
import { PageHero } from "@/components/shell/PageHero";
import { PosterGrid } from "@/components/video/PosterGrid";
import { useSeasonName } from "@/components/video/season";
import { parseSeason } from "./Filters";
import type { Domain } from "./domain";
import s from "./Browse.module.css";

const PAGE_SIZE = 40;

/** 维度的值读成人话: 地区码按界面语言叫 (浏览器自带的 Intl.DisplayNames), 季度读成「2024 秋季」, 其余原样 */
function useFacetValueLabel(): (field: string, value: string) => string {
  const locale = useLocale();
  const seasonName = useSeasonName();
  return (field, value) => {
    if (field === "country") return displayName(value, "region", locale);
    if (field === "season") {
      const x = parseSeason(value);
      return x ? `${x.year} ${seasonName(x.season)}` : value;
    }
    return value;
  };
}

export function FacetResults({ domain }: { domain: Domain }) {
  const q = useSearchParams();
  const type = q.get("type") as MediaType | null;
  const field = q.get("field") as FacetField | null;
  const value = q.get("value");
  const src = domain.types.find((x) => x.mediaType === type);
  if (!type || !field || !value || !src) return <Invalid />;
  return <Results key={`${type}-${field}-${value}`} domain={domain} type={type} field={field} value={value} label={q.get("label")} />;
}

function Invalid() {
  const b = useTranslations("browse");
  return (
    <div className={s.wide}>
      <SectionEmpty title={b("grid.empty")} />
    </div>
  );
}

function Results({ domain, type, field, value, label }: { domain: Domain; type: MediaType; field: FacetField; value: string; label: string | null }) {
  const w = useTranslations("work");
  const b = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const valueLabel = useFacetValueLabel();
  const [total, setTotal] = useState<number | undefined>(undefined);
  const [feature, setFeature] = useState<MediaCard | null>(null);
  const src = domain.types.find((x) => x.mediaType === type)!;
  const fieldName = label || (w.has(`facet.${field}`) ? w(`facet.${field}`) : field);
  const shown = valueLabel(field, value);
  useCrumbs([{ label: typeLabel(type), href: domain.browseHref(type) }, { label: shown }]);
  const loadPage = (cursor?: string) => browseByFacet({ mediaType: type, field, value, limit: PAGE_SIZE, cursor });
  return (
    <>
      <PageHero small eyebrow={`${fieldName} · ${typeLabel(type)}`} title={shown} count={total !== undefined ? b("worksN", { n: total }) : undefined} feature={feature} />
      <div className={s.wide}>
        <div className={s.body}>
          <PosterGrid skeletonType={type} shape={src.card} loadPage={loadPage} onTotal={setTotal} onFirst={setFeature} />
        </div>
      </div>
    </>
  );
}
