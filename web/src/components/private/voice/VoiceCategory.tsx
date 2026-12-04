"use client";

/**
 * 音声的分类页 (/private?type=voice) —— 没有封面, 按系列聚合:
 *   矮头部 (一片声纹) →「只看：全部 / 有声剧 / 喊麦」+ 作者胶囊 → 系列 (卡片网格) → 单篇 (两栏的行, 滚动加载)
 * ⭐ 系列清单 (/browse/voice/series) 与单篇 (/browse/voice?singlesOnly=true) 用同一个「成系列」门槛, 不重不漏, 都在后端分;
 *   ⛔ 前端不拿音声列表自己按系列分组。只看哪一档写在网址里 (?sub=)。
 */
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { listVoice, listVoiceSeries } from "@/api/v2/generated/browse/browse";
import type { ListVoiceVoiceType } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, SectionFailure, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { patchHref } from "@/components/browse/Filters";
import { InfiniteRows } from "@/components/browse/VoiceRows";
import type { TypeSource } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { useFacetName } from "@/components/browse/facetName";
import b from "@/components/browse/Browse.module.css";
import { useCrumbs } from "@/components/shell/chrome";
import { facetHref } from "@/components/shell/routes";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { PrivateHead } from "../heads/PrivateHead";
import { loadFacetValues, DIRECTORY_LIMIT } from "../sections/FacetRail";
import { VoiceSeriesGrid } from "../sections/VoiceSeries";

const AUTHOR_CHIPS = 8;
const PAGE = 40;

export function VoiceCategory({ src }: { src: TypeSource }) {
  const t = useTranslations("private.voice");
  const tp = useTranslations("private");
  const tb = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const facetName = useFacetName();
  const params = useSearchParams();
  const href = patchHref(privateDomain.homeHref, params);
  const sub = src.subFilters?.find((f) => f.value === params.get("sub"))?.value as ListVoiceVoiceType | undefined;
  const n = useLibraryCounts()?.get("voice");
  useCrumbs([{ label: tp("title"), href: privateDomain.homeHref }, { label: typeLabel("voice") }]);
  // 头部的数是整个音声的 (不随「只看」变); 下面的系列网格按「只看」各取各的
  const allSeries = useSection(async () => (await listVoiceSeries({}))?.items.length ?? 0);
  const authors = useSection(() => loadFacetValues("voice", "author", DIRECTORY_LIMIT));
  const seriesN = allSeries.state.status === "loaded" ? allSeries.state.data : undefined;
  const authorList = authors.state.status === "loaded" ? authors.state.data : [];
  return (
    <>
      <PrivateHead
        small
        wave={7}
        eyebrow={tp("title")}
        title={typeLabel("voice")}
        count={n !== undefined ? t("episodesN", { n }) : undefined}
        sub={seriesN !== undefined && authors.state.status === "loaded" ? t("sub", { s: seriesN, a: authorList.length }) : undefined}
      />
      <div className={b.wide}>
        <div className={b.body}>
          <div className={b.filters}>
            <b>{tb("only")}</b>
            <ChipRow label={tb("only")}>
              <ScopeChip selected={!sub} keepScroll href={href({ sub: null })}>
                {tb("sub.all")}
              </ScopeChip>
              {src.subFilters?.map((f) => (
                <ScopeChip key={f.value} selected={sub === f.value} keepScroll href={href({ sub: f.value })}>
                  {tb(`sub.${f.labelKey}`)}
                </ScopeChip>
              ))}
            </ChipRow>
            {authorList.length > 0 && (
              <>
                <b>{facetName("voice", "author")}</b>
                <ChipRow label={facetName("voice", "author")}>
                  {authorList.slice(0, AUTHOR_CHIPS).map((x) => (
                    <ScopeChip key={x.value} href={facetHref("voice", "author", x.value)} count={x.count}>
                      {x.value}
                    </ScopeChip>
                  ))}
                </ChipRow>
              </>
            )}
          </div>
        </div>
        <SeriesSection key={sub ?? "all"} sub={sub} />
        <ShelfRow title={t("singles")} noArrows>
          <InfiniteRows key={sub ?? "all"} two loadPage={(cursor) => listVoice({ singlesOnly: true, voiceType: sub, limit: PAGE, cursor })} />
        </ShelfRow>
      </div>
    </>
  );
}

/** 系列 (卡片网格): 换「只看」时整段重建 */
function SeriesSection({ sub }: { sub?: ListVoiceVoiceType }) {
  const t = useTranslations("private.voice");
  const { state, reload } = useSection(async () => (await listVoiceSeries({ voiceType: sub }))?.items ?? []);
  if (state.status === "loaded" && state.data.length === 0) return null;
  return (
    <ShelfRow first title={t("series")} sub={state.status === "loaded" ? t("seriesSub", { n: state.data.length }) : undefined} noArrows>
      {state.status === "failed" ? <SectionFailure onRetry={reload} /> : <VoiceSeriesGrid items={state.status === "loaded" ? state.data : null} />}
    </ShelfRow>
  );
}
