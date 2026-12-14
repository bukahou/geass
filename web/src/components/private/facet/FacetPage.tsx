"use client";

/**
 * 私密的维度页 (/private/by?type=&field=&value=[&tag=]) —— 某位主演 / 某个系列 / 某家厂牌 / 某个题材:
 *   矮头部: 小标签「主演 · AV」+ 名字 + 部数 + 一句 (年份跨度 · 多出自哪两家), 右边一排结果里最靠前几部的封面
 *   → 题材筛选 (这些作品里有哪些题材, 再按题材筛) →〔有才出〕一起出演过 → 墙 (滚动加载)
 * ⭐ 说明里的数字、题材、一起出演的人都由后端聚合 (/browse/facet-summary, 题材维度也支持); 系列按卷号正序也是后端排的。⛔ 前端不拿列表自己数。
 * ⭐ 主演页的卡片写片名 (这一页全是她的作品, 不重复写主演名); 系列页的卡片标出第几卷 (cardMode)。
 * ⭐ 音声的维度页 (作者 / 系列) 是行列表。
 */
import { useState } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { browseByFacet, getFacetSummary } from "@/api/v2/generated/browse/browse";
import type { FacetField, MediaCard, MediaType } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, SectionEmpty, useMediaTypeLabel, useSection } from "@/components/desk";
import { parseTag, patchHref } from "@/components/browse/Filters";
import { InfiniteRows } from "@/components/browse/VoiceRows";
import { sourceOf, type TypeSource } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { useFacetName } from "@/components/browse/facetName";
import b from "@/components/browse/Browse.module.css";
import { useCrumbs } from "@/components/shell/chrome";
import { facetHref } from "@/components/shell/routes";
import { PosterGrid } from "@/components/video/PosterGrid";
import { CardModeContext, type CardMode } from "../cards/cardMode";
import { yearSpan } from "../cards/Tiles";
import { PrivateHead } from "../heads/PrivateHead";
import { countPartsText } from "@/components/voice/countParts";

const PAGE = 40;
/** 头部右边排几张封面 (竖版海报一排 7 张, 横版 3 张) */
const STRIP = { jacket: 7, wide: 3 };
/** 这一页是某一个人的 ⇒ 卡片写片名 */
const PERSON_FIELDS: string[] = ["actress", "actor"];

export function PrivateFacetPage() {
  const q = useSearchParams();
  const src = sourceOf(privateDomain, q.get("type"));
  const field = q.get("field") as FacetField | null;
  const value = q.get("value");
  if (!src || !field || !value) return <Invalid />;
  return <FacetBody key={`${src.mediaType}-${field}-${value}-${q.get("tag") ?? ""}`} src={src} field={field} value={value} params={q} />;
}

function Invalid() {
  const t = useTranslations("browse");
  return (
    <div className={b.wide}>
      <SectionEmpty title={t("grid.empty")} />
    </div>
  );
}

function FacetBody({ src, field, value, params }: { src: TypeSource; field: FacetField; value: string; params: URLSearchParams }) {
  const t = useTranslations("private.facet");
  const tp = useTranslations("private");
  const tb = useTranslations("browse");
  // 音声的部数可能跨两个库: 后端按库拆开给段 (countParts), 照段写「9 集 · 127 首」; 其余类型不给段
  const tv = useTranslations("voice");
  const typeLabel = useMediaTypeLabel();
  const facetName = useFacetName();
  const type: MediaType = src.mediaType;
  // 题材筛选: 主演 / 厂牌 / 系列页是「这些作品里的题材」, 题材页是「这些作品里的其它题材」(后端已去掉本身那几个), 一样再按一个题材筛
  const tag = parseTag(params.get("tag"));
  const title = field === "tag" ? (params.get("name") ?? value) : value;
  const href = patchHref("/private/by", params);
  const [lead, setLead] = useState<MediaCard[]>([]);
  const summary = useSection(() => getFacetSummary({ mediaType: type, field, value }));
  const sm = summary.state.status === "loaded" ? summary.state.data : null;
  useCrumbs([{ label: tp("title"), href: privateDomain.homeHref }, { label: typeLabel(type), href: privateDomain.browseHref(type) }, { label: title }]);

  const rows = src.homeAs === "rows";
  const span = yearSpan(sm?.firstYear, sm?.lastYear);
  const makers = sm?.topMakers?.map((x) => x.name).join(tp("listSep")) ?? "";
  const sub = [span && tp("yearsSpan", { span }), makers && t("mostlyFrom", { names: makers })].filter(Boolean).join(" · ");
  const tags = (sm?.tags ?? []).filter((x) => x.name);
  const mode: CardMode = PERSON_FIELDS.includes(field) ? { lead: "title" } : field === "series" ? { volume: true } : {};
  const loadPage = (cursor?: string) =>
    browseByFacet({ mediaType: type, field, value, tag: tag !== null ? String(tag) : undefined, limit: PAGE, cursor }).then((page) => {
      if (!cursor) setLead(page?.items ?? []);
      return page;
    });
  const strip = lead.slice(0, src.card === "wide" ? STRIP.wide : STRIP.jacket).map((c) => c.coverUrl).filter(Boolean);

  return (
    <>
      <PrivateHead
        small
        eyebrow={`${facetName(type, field)} · ${typeLabel(type)}`}
        title={title}
        count={sm ? (countPartsText(tv, sm.countParts) ?? (rows ? t("episodesN", { n: sm.count }) : tb("worksN", { n: sm.count }))) : undefined}
        sub={sub || undefined}
        wave={rows ? value.length * 13 : undefined}
        posters={rows || src.card === "wide" ? undefined : strip}
        images={src.card === "wide" ? strip : undefined}
      />
      <div className={b.wide}>
        <div className={b.body}>
          {tags.length > 0 && (
            <div className={b.filters}>
              <b>{tb("tagHeading")}</b>
              <ChipRow label={tb("tagHeading")}>
                <ScopeChip selected={tag === null} keepScroll href={href({ tag: null })}>
                  {tb("sub.all")}
                </ScopeChip>
                {tags.map((x) => (
                  <ScopeChip key={x.id} selected={tag === x.id} keepScroll href={href({ tag: String(x.id) })} count={x.count}>
                    {x.name}
                  </ScopeChip>
                ))}
              </ChipRow>
            </div>
          )}
          {sm?.coStars && sm.coStars.length > 0 && (
            <div className={b.filters}>
              <b>{t("coStars")}</b>
              <ChipRow label={t("coStars")}>
                {sm.coStars.map((x) => (
                  <ScopeChip key={x.name} href={facetHref(type, field, x.name)} count={x.count}>
                    {x.name}
                  </ScopeChip>
                ))}
              </ChipRow>
            </div>
          )}
          {rows ? (
            <InfiniteRows two loadPage={loadPage} />
          ) : (
            <CardModeContext.Provider value={mode}>
              <PosterGrid skeletonType={type} shape={src.card} loadPage={loadPage} />
            </CardModeContext.Provider>
          )}
        </div>
      </div>
    </>
  );
}
